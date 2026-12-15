package observe

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPrometheusExport(t *testing.T) {
	m, err := Start(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown(context.Background())
	for _, outcome := range []string{"failed", "applied", "duplicate"} {
		m.Record(t.Context(), "consume", outcome, time.Now())
	}
	r := httptest.NewRecorder()
	m.Handler.ServeHTTP(r, httptest.NewRequest("GET", "/metrics", nil))
	if r.Code != 200 {
		t.Fatal(r.Code)
	}
	body := r.Body.String()
	for _, want := range []string{"tracking_events_total{", "tracking_processing_seconds_bucket{", `stage="consume"`, `outcome="duplicate"`, `outcome="applied"`, `outcome="failed"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
}
