package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/store"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/twmb/franz-go/pkg/kgo"
)

func demoRequest(action string) *http.Request {
	req := httptest.NewRequest("POST", "http://localhost:8080/demo/orders/"+id+"/"+action, nil)
	req.Header.Set("X-Brewdrop-Demo", "1")
	req.Header.Set("Origin", "http://localhost:8080")
	return req
}

func TestDemoConsumerConfirmation(t *testing.T) {
	for _, tc := range []struct {
		action  string
		state   tracking.Status
		want    tracking.EventType
		outcome string
	}{
		{"dispatch", tracking.Received, tracking.EventDispatched, "applied"},
		{"deliver", tracking.OutForDelivery, tracking.EventDelivered, "applied"},
		{"out-of-order", tracking.Received, tracking.EventDelivered, "rejected"},
		{"out-of-order", tracking.Delivered, tracking.EventReceived, "rejected"},
		{"replay", tracking.Received, tracking.EventReceived, "duplicate"},
		{"replay", tracking.OutForDelivery, tracking.EventDispatched, "duplicate"},
		{"replay", tracking.Delivered, tracking.EventDelivered, "duplicate"},
		{"invalid", tracking.Received, "", "dead_lettered"},
	} {
		t.Run(tc.action+"/"+string(tc.state), func(t *testing.T) {
			last := tracking.Change{EventID: "previous", Status: tc.state, OccurredAt: time.Now().UTC()}
			demo := &Demo{DB: fakeReader{rows: []tracking.Change{last}}}
			committed := false
			dlq := false
			consumer := Consumer{
				Record: ignore,
				Process: func(_ context.Context, e tracking.Event) (store.Outcome, error) {
					if e.OrderID != id || e.Type != tc.want || tc.want == "" {
						t.Fatalf("unexpected event: %+v", e)
					}
					if tc.action == "replay" {
						if e.ID != last.EventID || !e.OccurredAt.Equal(last.OccurredAt) {
							t.Fatal("changed replay")
						}
					} else if e.ID == last.EventID || e.ID == "" {
						t.Fatal("missing new event ID")
					}
					return store.Outcome(tc.outcome), nil
				},
				Publish: func(_ context.Context, r *kgo.Record) error {
					if r.Topic != DeadLetters || tc.action != "invalid" {
						t.Fatal("unexpected DLQ record")
					}
					dlq = true
					return nil
				},
				Committed: func(r *kgo.Record, outcome string) {
					if !committed {
						t.Fatal("acknowledged before commit")
					}
					demo.Committed(r, outcome)
				},
			}
			demo.Publish = func(ctx context.Context, r *kgo.Record) error {
				if r.Topic != Topic || string(r.Key) != id {
					t.Fatal("bad key or topic")
				}
				r.Partition, r.Offset = 2, 42
				return consumer.handle(ctx, r, func(context.Context, ...*kgo.Record) error {
					committed = true
					return nil
				})
			}
			resp := httptest.NewRecorder()
			demo.Handler().ServeHTTP(resp, demoRequest(tc.action))
			var reply demoReply
			if resp.Code != 200 || json.Unmarshal(resp.Body.Bytes(), &reply) != nil || reply.Outcome != tc.outcome || reply.Partition != 2 || reply.Offset != 42 || dlq != (tc.action == "invalid") {
				t.Fatalf("unexpected response %d %s", resp.Code, resp.Body.String())
			}
		})
	}
}

func TestDemoGuards(t *testing.T) {
	db := fakeReader{rows: []tracking.Change{{Status: tracking.Received}}}
	demo := &Demo{DB: db, Publish: func(context.Context, *kgo.Record) error { t.Fatal("unexpected publish"); return nil }}
	for _, tc := range []struct {
		name   string
		code   int
		change func(*http.Request)
	}{
		{"foreign origin", 403, func(r *http.Request) { r.Header.Set("Origin", "https://other.example") }},
		{"foreign host", 403, func(r *http.Request) { r.Host = "other.example" }},
		{"no header", 403, func(r *http.Request) { r.Header.Del("X-Brewdrop-Demo") }},
		{"custom payload", 400, func(r *http.Request) { r.ContentLength = 1 }},
		{"invalid UUID", 400, func(r *http.Request) { r.URL.Path = "/demo/orders/bad/dispatch" }},
		{"unknown command", 400, func(r *http.Request) { r.URL.Path += "-custom" }},
		{"wrong predecessor", 409, func(r *http.Request) { r.URL.Path = demoRequest("deliver").URL.Path }},
		{"no history", 404, func(*http.Request) { demo.DB = fakeReader{} }},
		{"database down", 503, func(*http.Request) { demo.DB = fakeReader{err: unavailable} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			demo.DB = db
			req := demoRequest("dispatch")
			tc.change(req)
			res := httptest.NewRecorder()
			demo.Handler().ServeHTTP(res, req)
			if res.Code != tc.code {
				t.Fatalf("got %d, want %d", res.Code, tc.code)
			}
		})
	}
	res := httptest.NewRecorder()
	Handler(db, http.NotFoundHandler()).ServeHTTP(res, demoRequest("dispatch"))
	if res.Code != 404 {
		t.Fatal("simulator exposed on read API")
	}
}

func TestDemoUnconfirmed(t *testing.T) {
	for _, failed := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		d := &Demo{DB: fakeReader{rows: []tracking.Change{{Status: tracking.Received}}}}
		var record *kgo.Record
		d.Publish = func(_ context.Context, r *kgo.Record) error {
			record = r
			cancel()
			if failed {
				return unavailable
			}
			return nil
		}
		res := httptest.NewRecorder()
		d.Handler().ServeHTTP(res, demoRequest("dispatch").WithContext(ctx))
		if failed {
			if res.Code != 503 {
				t.Fatal("publish error concealed")
			}
		} else {
			var reply demoReply
			if res.Code != 202 || json.Unmarshal(res.Body.Bytes(), &reply) != nil || reply.Outcome != "pending" {
				t.Fatal("unconfirmed result reported as processed")
			}
		}
		d.waiting.Range(func(any, any) bool { t.Fatal("leaked waiter"); return false })
		d.Committed(record, "applied")
	}
}

func TestDemoHealth(t *testing.T) {
	d := &Demo{PingKafka: func(context.Context) error { return unavailable }, PingPostgres: func(context.Context) error { return nil }}
	res := httptest.NewRecorder()
	d.Handler().ServeHTTP(res, httptest.NewRequest("GET", "http://localhost/demo/health", nil))
	var checks map[string]bool
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &checks) != nil || len(checks) != 2 || checks["kafka"] || !checks["postgres"] {
		t.Fatal(res.Body.String())
	}
}
