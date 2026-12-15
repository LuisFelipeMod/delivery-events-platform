package transport

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/google/uuid"
)

var invalidOrder = errors.New("invalid order.created")

func orderID(s string) (string, error) {
	id, err := uuid.Parse(s)
	if err != nil || len(s) != 36 {
		return "", errors.New("invalid order ID")
	}
	return id.String(), nil
}

func validID(id string) bool { return strings.TrimSpace(id) != "" && !strings.ContainsRune(id, 0) }

func fromQueue(body string) (tracking.Event, error) {
	var empty tracking.Event
	var envelope struct {
		Type    string
		Message string
	}
	if !utf8.ValidString(body) || json.Unmarshal([]byte(body), &envelope) != nil {
		return empty, invalidOrder
	}
	if envelope.Type != "" {
		if envelope.Type != "Notification" {
			return empty, invalidOrder
		}
		body = envelope.Message
	}
	var raw struct {
		EventID, EventType string
		OccurredAt         time.Time
		Order              struct {
			ID, CustomerName, Address string
			Notes                     *string
			CreatedAt                 time.Time
			Items                     []struct {
				SKU, Name string
				Quantity  int
			}
		}
	}
	if json.Unmarshal([]byte(body), &raw) != nil {
		return empty, invalidOrder
	}
	o := raw.Order
	id, err := orderID(o.ID)
	if err != nil || raw.EventType != "order.created" || !validID(raw.EventID) ||
		raw.OccurredAt.IsZero() || !raw.OccurredAt.Equal(o.CreatedAt) ||
		strings.TrimSpace(o.CustomerName) == "" || strings.TrimSpace(o.Address) == "" || len(o.Items) == 0 {
		return empty, invalidOrder
	}
	for _, item := range o.Items {
		if strings.TrimSpace(item.SKU) == "" || strings.TrimSpace(item.Name) == "" || item.Quantity < 1 {
			return empty, invalidOrder
		}
	}
	return tracking.Event{ID: raw.EventID, OrderID: id, Type: tracking.EventReceived, OccurredAt: raw.OccurredAt.UTC()}, nil
}

// Require the four exact field names once each. Keep errors independent of payloads.
func decode(key, value []byte) (tracking.Event, error) {
	var e tracking.Event
	invalid := errors.New("invalid tracking payload")
	dec := json.NewDecoder(bytes.NewReader(value))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') || !utf8.Valid(value) {
		return e, invalid
	}
	fields := map[string]any{"eventId": &e.ID, "orderId": &e.OrderID, "eventType": &e.Type, "occurredAt": &e.OccurredAt}
	for dec.More() {
		token, err := dec.Token()
		name, ok := token.(string)
		if err != nil || !ok || fields[name] == nil || dec.Decode(fields[name]) != nil {
			return e, invalid
		}
		delete(fields, name)
	}
	if token, err := dec.Token(); err != nil || token != json.Delim('}') || len(fields) != 0 {
		return e, invalid
	}
	if _, err := dec.Token(); err != io.EOF {
		return e, invalid
	}
	id, err := orderID(e.OrderID)
	_, offset := e.OccurredAt.Zone()
	if err != nil || !validID(e.ID) || e.OccurredAt.IsZero() || offset != 0 {
		return e, invalid
	}
	if string(key) != e.OrderID {
		return e, errors.New("order ID and key differ")
	}
	e.OrderID = id
	switch e.Type {
	case tracking.EventReceived, tracking.EventDispatched, tracking.EventDelivered:
		return e, nil
	default:
		return e, errors.New("unknown tracking event type")
	}
}
