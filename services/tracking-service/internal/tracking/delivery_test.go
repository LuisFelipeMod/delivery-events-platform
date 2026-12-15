package tracking

import (
	"testing"
	"time"
)

func TestRejectedReplay(t *testing.T) {
	const id = "22222222-2222-4222-8222-222222222222"
	d := NewDelivery(id)
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	start := Event{"E1", id, EventReceived, at}
	early := Event{"E2", id, EventDelivered, at.Add(time.Minute)}
	dispatch := Event{"E3", id, EventDispatched, at.Add(2 * time.Minute)}
	fresh := Event{"E4", id, EventDelivered, at.Add(3 * time.Minute)}

	receipts := make(map[string]Receipt)
	steps := []struct {
		event     Event
		rejection error
		status    Status
		length    int
	}{
		{start, nil, Received, 1},
		{early, ErrInvalidTransition, Received, 1},
		{dispatch, nil, OutForDelivery, 2},
		{early, ErrInvalidTransition, OutForDelivery, 2},
		{fresh, nil, Delivered, 3},
		{start, nil, Delivered, 3},
	}

	for i, step := range steps {
		saved, seen := receipts[step.event.ID]
		var prior *Receipt
		if seen {
			prior = &saved
		}
		result, err := d.Apply(step.event, prior)
		if err != nil || result.Rejection != step.rejection {
			t.Fatalf("step %d: result=%+v err=%v", i+1, result, err)
		}
		if !seen {
			receipts[step.event.ID] = result
		}
		if d.Status() != step.status || len(d.History()) != step.length {
			t.Fatalf("step %d: status=%q history=%v", i+1, d.Status(), d.History())
		}
	}
	for i, want := range []string{"E1", "E3", "E4"} {
		if d.History()[i].EventID != want {
			t.Fatalf("history[%d] should contain %s", i, want)
		}
	}
}

func TestConflict(t *testing.T) {
	const a = "22222222-2222-4222-8222-222222222222"
	const b = "33333333-3333-4333-8333-333333333333"
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	original := Event{"E1", a, EventReceived, at}
	first, other := NewDelivery(a), NewDelivery(b)
	prior, err := first.Apply(original, nil)
	if err != nil || prior.Rejection != nil {
		t.Fatal("expected the first event to be applied")
	}
	for _, tc := range []struct {
		target *Delivery
		event  Event
	}{
		{first, Event{"E1", a, EventDispatched, at}},
		{first, Event{"E1", a, EventReceived, at.Add(time.Second)}},
		{other, Event{"E1", b, EventReceived, at}},
	} {
		_, err := tc.target.Apply(tc.event, &prior)
		if err != ErrConflict || prior.Event != original {
			t.Errorf("expected conflict for %+v, got %v", tc.event, err)
		}
	}
	if len(first.History()) != 1 || other.Status() != Untracked {
		t.Fatal("a conflict changed an order")
	}
}

func TestHistory(t *testing.T) {
	const id = "22222222-2222-4222-8222-222222222222"
	d := NewDelivery(id)
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, e := range []Event{
		{"E1", id, EventReceived, at},
		{"E2", id, EventDispatched, at.Add(-time.Minute)},
	} {
		got, err := d.Apply(e, nil)
		if err != nil || got.Rejection != nil {
			t.Fatalf("could not apply %s", e.ID)
		}
	}
	history := d.History()
	if len(history) != 2 || history[1].EventID != "E2" ||
		!history[1].OccurredAt.Before(history[0].OccurredAt) {
		t.Fatal("preserve application order and original times")
	}
	history[1].Status = Delivered
	if d.Status() != OutForDelivery {
		t.Fatal("the caller changed the internal history")
	}
}
