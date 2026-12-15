package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/store"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	Topic       = "tracking-events"
	DeadLetters = "tracking-events-dlq"
)

type Publish func(context.Context, *kgo.Record) error
type Process func(context.Context, tracking.Event) (store.Outcome, error)
type Measure func(context.Context, string, string, time.Time)

func Producer(brokers []string) (*kgo.Client, error) {
	return kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.RecordDeliveryTimeout(10*time.Second), kgo.AllowAutoTopicCreation())
}

func Send(c *kgo.Client) Publish {
	return func(ctx context.Context, r *kgo.Record) error {
		return c.ProduceSync(ctx, r).FirstErr()
	}
}

func PublishEvent(ctx context.Context, send Publish, e tracking.Event) error {
	ctx, span := otel.Tracer("tracking").Start(ctx, "tracking.publish", trace.WithSpanKind(trace.SpanKindProducer))
	defer span.End()
	span.SetAttributes(attribute.String("order.id", e.OrderID), attribute.String("event.id", e.ID))
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	record := &kgo.Record{Topic: Topic, Key: []byte(e.OrderID), Value: body}
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	for key, value := range carrier {
		record.Headers = append(record.Headers, kgo.RecordHeader{Key: key, Value: []byte(value)})
	}
	err = send(ctx, record)
	if err != nil {
		span.SetStatus(codes.Error, "Kafka publish failed")
	}
	return err
}

type Consumer struct {
	Process   Process
	Publish   Publish
	Record    Measure
	Committed func(*kgo.Record, string)
}

type diagnostic struct {
	Topic     string `json:"topic"`
	Partition int32  `json:"partition"`
	Offset    int64  `json:"offset"`
	Reason    string `json:"reason"`
}

func (c Consumer) handle(ctx context.Context, r *kgo.Record, commit func(context.Context, ...*kgo.Record) error) error {
	start := time.Now()
	carrier := propagation.MapCarrier{}
	for _, h := range r.Headers {
		carrier[h.Key] = string(h.Value)
	}
	ctx = otel.GetTextMapPropagator().Extract(ctx, carrier)
	ctx, span := otel.Tracer("tracking").Start(ctx, "tracking.consume", trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()
	log := slog.With("stage", "consume", "topic", r.Topic, "partition", r.Partition, "offset", r.Offset, "traceId", span.SpanContext().TraceID().String())
	outcome := "failed"
	defer func() {
		c.Record(ctx, "consume", outcome, start)
		span.SetAttributes(attribute.String("outcome", outcome))
		if outcome == "failed" {
			span.SetStatus(codes.Error, "processing failed")
		}
	}()
	event, err := decode(r.Key, r.Value)
	var result string
	if err != nil {
		log = log.With("reason", err.Error())
		data, _ := json.Marshal(diagnostic{r.Topic, r.Partition, r.Offset, err.Error()})
		key := fmt.Sprintf("%s:%d:%d", r.Topic, r.Partition, r.Offset)
		if err = c.Publish(ctx, &kgo.Record{Topic: DeadLetters, Key: []byte(key), Value: data}); err != nil {
			log.Error("DLQ publish failed", "outcome", "failed")
			return err
		}
		result = "dead_lettered"
	} else {
		log = log.With("orderId", event.OrderID, "eventId", event.ID)
		span.SetAttributes(attribute.String("order.id", event.OrderID), attribute.String("event.id", event.ID))
		decision, err := c.Process(ctx, event)
		if err != nil {
			log.Error("storage failed", "outcome", "failed", "errorType", fmt.Sprintf("%T", err))
			return err
		}
		result = string(decision)
		switch decision {
		case store.Conflict:
			log = log.With("reason", "event ID reused with different data")
		case store.Rejected:
			log = log.With("reason", tracking.ErrInvalidTransition.Error())
		}
	}
	if err = commit(ctx, r); err != nil {
		log.Error("offset commit failed", "outcome", "failed")
		return err
	}
	outcome = result
	if c.Committed != nil {
		c.Committed(r, outcome)
	}
	log.Info("record handled", "outcome", outcome)
	return nil
}

func reader(brokers []string, group, topic string) (*kgo.Client, error) {
	return kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumerGroup(group),
		kgo.SessionTimeout(12*time.Second), kgo.HeartbeatInterval(3*time.Second),
		kgo.ConsumeTopics(topic), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(), kgo.BlockRebalanceOnPoll(), kgo.AllowAutoTopicCreation())
}

// Poll one record at a time. On failure discard the client's buffered fetches
// and rejoin at the last confirmed offset, including after a lost commit reply.
func (c Consumer) Run(ctx context.Context, brokers []string, group string) error {
	delay := time.Second
	for ctx.Err() == nil {
		client, err := reader(brokers, group, Topic)
		if err != nil {
			return err
		}
		for ctx.Err() == nil {
			batch := client.PollRecords(ctx, 1)
			if len(batch.Errors()) > 0 {
				if ctx.Err() == nil {
					slog.Warn("fetch failed", "stage", "consume", "reason", batch.Errors()[0].Err.Error())
				}
				break
			}
			if batch.Empty() {
				client.AllowRebalance()
				continue
			}
			r := batch.Records()[0]
			attempt, cancel := context.WithTimeout(ctx, 20*time.Second)
			err = c.handle(attempt, r, client.CommitRecords)
			cancel()
			if err != nil {
				break
			}
			client.AllowRebalance()
			delay = time.Second
		}
		client.CloseAllowingRebalance()
		if ctx.Err() == nil {
			slog.Warn("rejoining Kafka group", "stage", "consume", "backoff", delay)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(10*time.Second, 2*delay)
	}
	return nil
}
