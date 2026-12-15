package tracking

import "testing"

func TestNext(t *testing.T) {
	cases := []struct {
		name    string
		from    Status
		event   EventType
		want    Status
		wantErr error
	}{
		{"start", Untracked, EventReceived, Received, nil},
		{"dispatch before start", Untracked, EventDispatched, Untracked, ErrInvalidTransition},
		{"delivery before start", Untracked, EventDelivered, Untracked, ErrInvalidTransition},
		{"repeat receipt", Received, EventReceived, Received, ErrInvalidTransition},
		{"dispatch", Received, EventDispatched, OutForDelivery, nil},
		{"early delivery", Received, EventDelivered, Received, ErrInvalidTransition},
		{"regress after dispatch", OutForDelivery, EventReceived, OutForDelivery, ErrInvalidTransition},
		{"repeat dispatch", OutForDelivery, EventDispatched, OutForDelivery, ErrInvalidTransition},
		{"deliver", OutForDelivery, EventDelivered, Delivered, nil},
		{"restart", Delivered, EventReceived, Delivered, ErrInvalidTransition},
		{"redispatch", Delivered, EventDispatched, Delivered, ErrInvalidTransition},
		{"repeat delivery", Delivered, EventDelivered, Delivered, ErrInvalidTransition},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Next(tc.from, tc.event)
			if got != tc.want || err != tc.wantErr {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
