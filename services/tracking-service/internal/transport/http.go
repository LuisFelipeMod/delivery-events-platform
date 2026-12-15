package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
)

type HistoryReader interface {
	History(context.Context, string) ([]tracking.Change, error)
}
type Snapshot struct {
	OrderID string            `json:"orderId"`
	Status  tracking.Status   `json:"status"`
	History []tracking.Change `json:"history"`
}

func Handler(db HistoryReader, metrics http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "service": "tracking"})
	})
	mux.HandleFunc("GET /tracking/{orderId}", func(w http.ResponseWriter, r *http.Request) {
		id, err := orderID(r.PathValue("orderId"))
		if err != nil {
			http.Error(w, "invalid order ID", 400)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		history, err := db.History(ctx, id)
		if err != nil {
			http.Error(w, "tracking unavailable", 503)
			return
		}
		if len(history) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Snapshot{id, history[len(history)-1].Status, history})
	})
	return mux
}
