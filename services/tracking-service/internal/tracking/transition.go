package tracking

import "errors"

type Status string
type EventType string

const (
	Untracked      Status = ""
	Received       Status = "received"
	OutForDelivery Status = "out_for_delivery"
	Delivered      Status = "delivered"

	EventReceived   EventType = "tracking.received"
	EventDispatched EventType = "tracking.out_for_delivery"
	EventDelivered  EventType = "tracking.delivered"
)

var ErrInvalidTransition = errors.New("invalid delivery transition")

func Next(current Status, event EventType) (Status, error) {
	switch {
	case current == Untracked && event == EventReceived:
		return Received, nil
	case current == Received && event == EventDispatched:
		return OutForDelivery, nil
	case current == OutForDelivery && event == EventDelivered:
		return Delivered, nil
	default:
		return current, ErrInvalidTransition
	}
}
