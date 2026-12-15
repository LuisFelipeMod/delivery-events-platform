package transport

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/store"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
)

// Use a fresh topic on a disposable broker. A close with auto-commit disabled
// leaves the same durable state as a crash before the offset commit.
func TestKafkaRecovery(t *testing.T) {
	addr, url := os.Getenv("TRACKING_TEST_BROKER"), os.Getenv("TRACKING_TEST_DATABASE_URL")
	if addr == "" || url == "" {
		t.Skip("requires a disposable Kafka broker and test database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := store.Store{DB: db}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	topic := "recovery-" + id
	brokers := []string{addr}
	prod, err := Producer(brokers)
	if err != nil {
		t.Fatal(err)
	}
	defer prod.Close()
	send := Send(prod)
	e := tracking.Event{ID: uuid.NewString(), OrderID: id, Type: tracking.EventReceived, OccurredAt: time.Now().UTC()}
	defer db.Exec(context.Background(), "DELETE FROM tracking_events WHERE order_id=$1", id)
	for _, kind := range []tracking.EventType{tracking.EventReceived, tracking.EventDispatched} {
		e.ID = uuid.NewString()
		e.Type = kind
		value, _ := json.Marshal(e)
		if err = send(ctx, &kgo.Record{Key: []byte(id), Topic: topic, Value: value}); err != nil {
			t.Fatal(err)
		}
	}
	var outcomes []string
	c := Consumer{Process: s.Process, Publish: send, Record: func(_ context.Context, stage, outcome string, _ time.Time) { outcomes = append(outcomes, outcome) }}
	for pass := 0; pass < 2; pass++ {
		func() {
			client, err := reader(brokers, topic, topic)
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseAllowingRebalance()
			receive := func(want int64) *kgo.Record {
				t.Helper()
				batch := client.PollRecords(ctx, 1)
				if err := batch.Err(); err != nil {
					t.Fatal(err)
				}
				r := batch.Records()[0]
				if r.Offset != want {
					t.Fatalf("offset %d want %d", r.Offset, want)
				}
				return r
			}
			first := receive(0)
			if pass == 0 {
				err = c.handle(ctx, first, func(context.Context, ...*kgo.Record) error { return unavailable })
				if !errors.Is(err, unavailable) {
					t.Fatal("expected simulated crash")
				}
				h, err := s.History(ctx, id)
				if err != nil || len(h) != 1 {
					t.Fatal(h, err)
				}
				return
			}
			if err = c.handle(ctx, first, client.CommitRecords); err != nil {
				t.Fatal(err)
			}
			client.AllowRebalance()
			if err = c.handle(ctx, receive(1), client.CommitRecords); err != nil {
				t.Fatal(err)
			}
		}()
	}
	rows, err := s.History(ctx, id)
	if err != nil || len(rows) != 2 || rows[1].Status != tracking.OutForDelivery ||
		len(outcomes) != 3 || outcomes[0] != "failed" || outcomes[1] != "duplicate" || outcomes[2] != "applied" {
		t.Fatal(rows, outcomes, err)
	}
}
