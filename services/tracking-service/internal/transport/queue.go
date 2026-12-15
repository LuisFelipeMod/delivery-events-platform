package transport

import (
	"context"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type Queue struct {
	Client  *sqs.Client
	URL     string
	Publish Publish
	Record  Measure
}

func (q Queue) forward(ctx context.Context, msg types.Message) {
	start := time.Now()
	log := slog.With("stage", "bridge", "messageId", aws.ToString(msg.MessageId))
	outcome := "failed"
	defer func() { q.Record(ctx, "bridge", outcome, start) }()
	event, err := fromQueue(aws.ToString(msg.Body))
	if err != nil {
		log.Warn("invalid order retained for redrive", "outcome", outcome)
		return
	}
	log = log.With("eventId", event.ID, "orderId", event.OrderID)
	if err = PublishEvent(ctx, q.Publish, event); err != nil {
		log.Error("Kafka publish failed", "outcome", outcome)
		return
	}
	_, err = q.Client.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: &q.URL, ReceiptHandle: msg.ReceiptHandle})
	if err != nil {
		log.Error("SQS deletion failed", "outcome", outcome)
		return
	}
	outcome = "published"
	log.Info("order forwarded", "outcome", outcome)
}

func (q Queue) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		start := time.Now()
		batch, err := q.Client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{QueueUrl: &q.URL, MaxNumberOfMessages: 1, WaitTimeSeconds: 5})
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			q.Record(ctx, "bridge", "failed", start)
			slog.Error("SQS receive failed", "stage", "bridge", "outcome", "failed")
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}
		for _, msg := range batch.Messages {
			attempt, cancel := context.WithTimeout(ctx, 20*time.Second)
			q.forward(attempt, msg)
			cancel()
		}
	}
	return nil
}
