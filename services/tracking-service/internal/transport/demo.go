package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

const demoHeader = "brewdrop-demo-id"

// Demo is scoped to the single local consumer. It never writes to the store.
type Demo struct {
	DB                      HistoryReader
	Publish                 Publish
	PingKafka, PingPostgres func(context.Context) error
	waiting                 sync.Map // request UUID -> chan string, only for in-flight requests
}

func (d *Demo) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /demo/health", d.health)
	mux.HandleFunc("POST /demo/orders/{orderId}/{action}", d.action)
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if host := (&url.URL{Host: r.Host}).Hostname(); host != "localhost" && host != "127.0.0.1" && host != "::1" {
			http.Error(w, "local demo only", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		protected.ServeHTTP(w, r)
	})
}

func (d *Demo) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	var kafka, postgres bool
	var wg sync.WaitGroup
	wg.Go(func() { kafka = d.PingKafka(ctx) == nil })
	wg.Go(func() { postgres = d.PingPostgres(ctx) == nil })
	wg.Wait()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"kafka": kafka, "postgres": postgres})
}

// Committed runs only after the offset commit, including for a confirmed DLQ send.
// Never block consumption if the browser disconnected or the request timed out.
func (d *Demo) Committed(r *kgo.Record, outcome string) {
	for _, h := range r.Headers {
		if h.Key != demoHeader {
			continue
		}
		if ch, ok := d.waiting.LoadAndDelete(string(h.Value)); ok {
			ch.(chan string) <- outcome
		}
	}
}

type demoReply struct {
	Outcome   string `json:"outcome"`
	Partition int32  `json:"partition"`
	Offset    int64  `json:"offset"`
	EventID   string `json:"eventId,omitempty"`
}

func (d *Demo) action(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Brewdrop-Demo") != "1" {
		http.Error(w, "demo header required", 403)
		return
	}
	id, err := orderID(r.PathValue("orderId"))
	if err != nil || r.ContentLength != 0 {
		http.Error(w, "invalid request", 400)
		return
	}
	action := r.PathValue("action")
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	history, err := d.DB.History(ctx, id)
	if err != nil {
		http.Error(w, "tracking unavailable", 503)
		return
	}
	if len(history) == 0 {
		http.Error(w, "order not tracked", 404)
		return
	}
	last := history[len(history)-1]
	e := tracking.Event{OrderID: id, ID: uuid.NewString(), OccurredAt: time.Now().UTC()}
	switch action {
	case "dispatch":
		if last.Status != tracking.Received {
			http.Error(w, "wrong status", 409)
			return
		}
		e.Type = tracking.EventDispatched
	case "deliver":
		if last.Status != tracking.OutForDelivery {
			http.Error(w, "wrong status", 409)
			return
		}
		e.Type = tracking.EventDelivered
	case "replay":
		e.ID, e.OccurredAt = last.EventID, last.OccurredAt
		e.Type = tracking.EventType("tracking." + string(last.Status))
	case "out-of-order":
		e.Type = tracking.EventReceived
		if last.Status == tracking.Received {
			e.Type = tracking.EventDelivered
		}
	case "invalid":
		e.ID = ""
	default:
		http.Error(w, "unknown action", 400)
		return
	}
	token := uuid.NewString()
	done := make(chan string, 1)
	d.waiting.Store(token, done)
	defer d.waiting.Delete(token)
	reply := demoReply{EventID: e.ID, Outcome: "pending"}
	publish := func(ctx context.Context, record *kgo.Record) error {
		record.Headers = append(record.Headers, kgo.RecordHeader{Key: demoHeader, Value: []byte(token)})
		if err := d.Publish(ctx, record); err != nil {
			return err
		}
		reply.Partition, reply.Offset = record.Partition, record.Offset
		return nil
	}
	if action == "invalid" {
		err = publish(ctx, &kgo.Record{Topic: Topic, Key: []byte(id), Value: []byte("{}")})
	} else {
		err = PublishEvent(ctx, publish, e)
	}
	if err != nil {
		http.Error(w, "publish not confirmed", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	select {
	case reply.Outcome = <-done:
	case <-ctx.Done():
		w.WriteHeader(http.StatusAccepted)
	}
	json.NewEncoder(w).Encode(reply)
}
