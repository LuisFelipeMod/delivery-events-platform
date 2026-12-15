// Command simulate publishes local delivery events, always keyed by order ID.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/transport"
	"github.com/google/uuid"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	base := flag.String("url", "http://localhost:8081", "tracking API URL")
	exercise := flag.Bool("exercise", false, "send an early delivery and replay it after dispatch")
	flag.Parse()
	id, err := uuid.Parse(flag.Arg(0))
	if err != nil || flag.NArg() != 1 {
		log.Fatal("usage: simulate [-exercise] <order UUID>")
	}
	client, err := transport.Producer(strings.Split(os.Getenv("KAFKA_BROKERS"), ","))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := run(ctx, *base, id.String(), *exercise, transport.Send(client)); err != nil {
		log.Fatal(err)
	}
}

func wait(ctx context.Context, url string, status tracking.Status) (transport.Snapshot, error) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return transport.Snapshot{}, err
		}
		res, err := http.DefaultClient.Do(req)
		var snapshot transport.Snapshot
		if err == nil {
			if res.StatusCode == 200 {
				err = json.NewDecoder(res.Body).Decode(&snapshot)
			}
			res.Body.Close()
			if err == nil && snapshot.Status == status {
				return snapshot, nil
			}
		}
		select {
		case <-ctx.Done():
			return snapshot, fmt.Errorf("waiting for %s: %w", status, ctx.Err())
		case <-ticker.C:
		}
	}
}

func run(ctx context.Context, base, id string, exercise bool, send transport.Publish) error {
	url := strings.TrimRight(base, "/") + "/tracking/" + id
	next := func(kind tracking.EventType) tracking.Event {
		return tracking.Event{ID: uuid.NewString(), OrderID: id, Type: kind, OccurredAt: time.Now().UTC()}
	}
	publish := func(e tracking.Event) error {
		for {
			err := transport.PublishEvent(ctx, send, e)
			if err == nil {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
	if _, err := wait(ctx, url, tracking.Received); err != nil {
		return err
	}
	var early tracking.Event
	if exercise {
		early = next(tracking.EventDelivered)
		if err := publish(early); err != nil {
			return err
		}
	}
	dispatch := next(tracking.EventDispatched)
	if err := publish(dispatch); err != nil {
		return err
	}
	if _, err := wait(ctx, url, tracking.OutForDelivery); err != nil {
		return err
	}
	if exercise {
		if err := publish(early); err != nil {
			return err
		}
	}
	final := next(tracking.EventDelivered)
	if err := publish(final); err != nil {
		return err
	}
	result, err := wait(ctx, url, tracking.Delivered)
	if err != nil {
		return err
	}
	h := result.History
	if len(h) != 3 || h[0].Status != tracking.Received || h[1].Status != tracking.OutForDelivery ||
		h[1].EventID != dispatch.ID || h[2].Status != tracking.Delivered || h[2].EventID != final.ID {
		return errors.New("unexpected history or replay was applied")
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
