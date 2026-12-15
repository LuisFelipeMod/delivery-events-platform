package tracking

import (
	"errors"
	"slices"
	"time"
)

var ErrWrongOrder = errors.New("wrong order")
var ErrConflict = errors.New("conflicting event")

type Event struct {
	ID         string    `json:"eventId"`
	OrderID    string    `json:"orderId"`
	Type       EventType `json:"eventType"`
	OccurredAt time.Time `json:"occurredAt"`
}

type Change struct {
	EventID    string    `json:"eventId"`
	Status     Status    `json:"status"`
	OccurredAt time.Time `json:"occurredAt"`
}

type Receipt struct {
	Event     Event
	Rejection error
}

type Delivery struct {
	orderID string
	history []Change
}

func NewDelivery(orderID string) *Delivery {
	return &Delivery{orderID: orderID}
}

// Restore rehydrates changes already committed in application order.
func Restore(orderID string, changes []Change) *Delivery {
	return &Delivery{orderID: orderID, history: slices.Clone(changes)}
}

func (d *Delivery) Status() Status {
	if len(d.history) == 0 {
		return Untracked
	}
	return d.history[len(d.history)-1].Status
}

func (d *Delivery) History() []Change {
	return slices.Clone(d.history)
}

// Apply expects a validated event and the result of a global lookup by event ID.
func (d *Delivery) Apply(e Event, prior *Receipt) (Receipt, error) {
	if e.OrderID != d.orderID {
		return Receipt{}, ErrWrongOrder
	}
	if prior != nil {
		original := prior.Event
		if original.ID != e.ID || original.OrderID != e.OrderID ||
			original.Type != e.Type || !original.OccurredAt.Equal(e.OccurredAt) {
			return Receipt{}, ErrConflict
		}
		return *prior, nil
	}
	next, err := Next(d.Status(), e.Type)
	if err == nil {
		d.history = append(d.history, Change{e.ID, next, e.OccurredAt})
	}
	return Receipt{Event: e, Rejection: err}, nil
}
