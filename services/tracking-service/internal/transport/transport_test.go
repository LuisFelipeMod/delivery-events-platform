package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/store"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/twmb/franz-go/pkg/kgo"
)

const id = "22222222-2222-4222-8222-222222222222"
const data = `{"eventId":"e1","eventType":"tracking.received","orderId":"` + id + `","occurredAt":"2026-01-01T00:00:00Z"}`

var unavailable = errors.New("offline")

func ignore(context.Context, string, string, time.Time) {}

func TestBridge(t *testing.T) {
	fixture, err := os.ReadFile("../../../../docs/specs/fixtures/order.created.json")
	if err != nil {
		t.Fatal(err)
	}
	envelope, _ := json.Marshal(map[string]string{"Type": "Notification", "Message": string(fixture)})
	for _, tc := range []struct {
		name, body string
		publishErr error
		want       []string
	}{
		{"raw", string(fixture), nil, []string{"publish", "delete"}},
		{"wrapped", string(envelope), nil, []string{"publish", "delete"}},
		{"outage", string(fixture), unavailable, []string{"publish"}},
		{"bad SNS", `{"Type":"Notification","Message":"x"}`, nil, nil},
		{"bad order", strings.Replace(string(fixture), `"quantity": 2`, `"quantity": 0`, 1), nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := make(chan string, 4)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasSuffix(r.Header.Get("X-Amz-Target"), ".DeleteMessage") {
					t.Error("unexpected SQS action")
				}
				calls <- "delete"
				w.Header().Set("Content-Type", "application/x-amz-json-1.0")
				fmt.Fprint(w, "{}")
			}))
			defer server.Close()
			client := sqs.New(sqs.Options{Region: "us-east-1", BaseEndpoint: &server.URL, Credentials: credentials.NewStaticCredentialsProvider("test", "test", "")})
			q := Queue{Client: client, URL: server.URL + "/tracking", Record: ignore, Publish: func(_ context.Context, r *kgo.Record) error {
				calls <- "publish"
				event, err := decode(r.Key, r.Value)
				if err != nil || r.Topic != Topic || event.OrderID != id || event.ID != "11111111-1111-4111-8111-111111111111" || event.Type != tracking.EventReceived || event.OccurredAt.Format(time.RFC3339) != "2026-01-01T00:00:00Z" {
					t.Errorf("invalid projection %s %v", r.Value, err)
				}
				return tc.publishErr
			}}
			q.forward(t.Context(), types.Message{Body: &tc.body, ReceiptHandle: aws.String("r")})
			close(calls)
			var got []string
			for call := range calls {
				got = append(got, call)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestInvalidKafkaRecords(t *testing.T) {
	for _, v := range []string{"{", data + " {}", strings.Replace(data, "e1", "", 1), strings.Replace(data, "received", "other", 1),
		strings.Replace(data, id, "x", 1), strings.Replace(data, "Z", "+01:00", 1),
		strings.Replace(data, "eventId", "EventID", 1), strings.Replace(data, "{", `{"notes":"private",`, 1),
		strings.Replace(data, "{", `{"eventId":"x",`, 1)} {
		if _, err := decode([]byte(id), []byte(v)); err == nil {
			t.Errorf("accepted %s", v)
		}
	}
	if _, err := decode([]byte("other"), []byte(data)); err == nil {
		t.Fatal("key mismatch accepted")
	}
}

func TestAckBarriers(t *testing.T) {
	for _, tc := range []struct {
		name, payload               string
		storeErr, dlqErr, commitErr error
		want                        string
	}{
		{"applied", data, nil, nil, nil, "store commit"},
		{"storage failed", data, unavailable, nil, nil, "store"},
		{"DLQ failed", "private", nil, unavailable, nil, "dlq"},
		{"DLQ ok", "private", nil, nil, nil, "dlq commit"},
		{"commit failed", data, nil, nil, unavailable, "store commit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			c := Consumer{Record: ignore, Process: func(context.Context, tracking.Event) (store.Outcome, error) {
				calls = append(calls, "store")
				return store.Applied, tc.storeErr
			}, Publish: func(_ context.Context, r *kgo.Record) error {
				calls = append(calls, "dlq")
				var problem diagnostic
				if json.Unmarshal(r.Value, &problem) != nil || problem.Topic != Topic || problem.Partition != 2 || problem.Offset != 17 || problem.Reason == "" || strings.Contains(string(r.Value), "private") || r.Topic != DeadLetters {
					t.Fatal("bad DLQ record")
				}
				return tc.dlqErr
			}}
			r := &kgo.Record{Key: []byte(id), Value: []byte(tc.payload), Topic: Topic, Partition: 2, Offset: 17}
			err := c.handle(t.Context(), r, func(_ context.Context, rs ...*kgo.Record) error {
				if len(rs) != 1 || rs[0] != r {
					t.Fatal("wrong offset")
				}
				calls = append(calls, "commit")
				return tc.commitErr
			})
			if strings.Join(calls, " ") != tc.want || (err != nil) != (tc.storeErr != nil || tc.dlqErr != nil || tc.commitErr != nil) {
				t.Fatal(calls, err)
			}
		})
	}
}

type fakeReader struct {
	rows []tracking.Change
	err  error
}

func (f fakeReader) History(context.Context, string) ([]tracking.Change, error) { return f.rows, f.err }
func TestHTTP(t *testing.T) {
	for _, tc := range []struct {
		path string
		db   fakeReader
		want int
	}{
		{"invalid", fakeReader{}, 400},
		{id, fakeReader{}, 404},
		{id, fakeReader{err: unavailable}, 503},
		{id, fakeReader{rows: []tracking.Change{{Status: tracking.Received, EventID: "e1"}, {Status: tracking.OutForDelivery, EventID: "e2"}}}, 200},
	} {
		res := httptest.NewRecorder()
		Handler(tc.db, http.NotFoundHandler()).ServeHTTP(res, httptest.NewRequest("GET", "/tracking/"+tc.path, nil))
		if res.Code != tc.want {
			t.Fatalf("got %d want %d", res.Code, tc.want)
		}
		if tc.want == 200 {
			var v Snapshot
			if json.Unmarshal(res.Body.Bytes(), &v) != nil || v.OrderID != id || v.Status != tracking.OutForDelivery || !slices.Equal(v.History, tc.db.rows) {
				t.Fatal(res.Body.String())
			}
		}
	}
}
