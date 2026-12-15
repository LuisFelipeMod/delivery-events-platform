package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/transport"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestSimulatorRetriesIdenticalEvent(t *testing.T) {
	id := uuid.NewString()
	d := tracking.NewDelivery(id)
	_, err := d.Apply(tracking.Event{ID: "start", OrderID: id, Type: tracking.EventReceived, OccurredAt: time.Now().UTC()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := make(chan transport.Snapshot, 1)
	state <- transport.Snapshot{OrderID: id, Status: d.Status(), History: d.History()}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		snapshot := <-state
		state <- snapshot
		json.NewEncoder(w).Encode(snapshot)
	}))
	defer api.Close()
	var first string
	attempts := 0
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	err = run(ctx, api.URL, id, false, func(ctx context.Context, r *kgo.Record) error {
		attempts++
		if attempts == 1 {
			first = string(r.Value)
			return errors.New("temporary outage")
		}
		if attempts == 2 && first != string(r.Value) {
			t.Fatal("retry payload changed")
		}
		var e tracking.Event
		if err := json.Unmarshal(r.Value, &e); err != nil {
			return err
		}
		result, err := d.Apply(e, nil)
		if err != nil {
			return err
		}
		<-state
		state <- transport.Snapshot{OrderID: id, Status: d.Status(), History: d.History()}
		return result.Rejection
	})
	if err != nil || attempts != 3 {
		t.Fatal(err, attempts)
	}
}
