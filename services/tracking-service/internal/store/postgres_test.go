package store

import (
	"context"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"sync"
	"testing"
	"time"
)

func testStore(t *testing.T) Store {
	t.Helper()
	url := os.Getenv("TRACKING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TRACKING_TEST_DATABASE_URL for PostgreSQL integration")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + uuid.NewString()[:8]
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer admin.Close()
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := Store{pool}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPostgresDecisions(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	id := uuid.NewString()
	at := time.Date(2026, 1, 10, 0, 0, 0, 123456789, time.UTC)
	process := func(e tracking.Event, want Outcome) {
		t.Helper()
		got, err := s.Process(ctx, e)
		if err != nil || got != want {
			t.Fatalf("%s got %s %v, want %s", e.ID, got, err, want)
		}
	}
	start := tracking.Event{ID: "e1", OrderID: id, Type: tracking.EventReceived, OccurredAt: at}
	early := tracking.Event{ID: "e2", OrderID: id, Type: tracking.EventDelivered, OccurredAt: at}
	dispatch := tracking.Event{ID: "e3", OrderID: id, Type: tracking.EventDispatched, OccurredAt: at.Add(-time.Minute)}
	process(start, Applied)
	process(early, Rejected)
	process(dispatch, Applied)
	process(early, Duplicate)
	process(start, Duplicate)
	for _, field := range []string{"order", "instant", "type"} {
		bad := start
		switch field {
		case "order":
			bad.OrderID = uuid.NewString()
		case "instant":
			bad.OccurredAt = at.Add(time.Nanosecond)
		case "type":
			bad.Type = tracking.EventDelivered
		}
		process(bad, Conflict)
		process(bad, Conflict)
	}
	early.ID = "e4"
	process(early, Applied)
	dispatch.ID = "e5"
	process(dispatch, Rejected)
	rows, err := s.History(ctx, id)
	if err != nil || len(rows) != 3 || rows[0].EventID != "e1" || rows[1].EventID != "e3" || rows[2].EventID != "e4" || !rows[0].OccurredAt.Equal(at) {
		t.Fatalf("history=%+v err=%v", rows, err)
	}
	var conflicts, rejected int
	err = s.DB.QueryRow(ctx, "SELECT (SELECT count(*) FROM tracking_conflicts),count(*) FROM tracking_events WHERE rejection IS NOT NULL").Scan(&conflicts, &rejected)
	if err != nil || conflicts != 3 || rejected != 2 {
		t.Fatalf("conflicts=%d rejected=%d err=%v", conflicts, rejected, err)
	}
}

func TestConcurrentDelivery(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	event := tracking.Event{ID: "one", OrderID: uuid.NewString(), Type: tracking.EventReceived, OccurredAt: time.Now().UTC()}
	var wg sync.WaitGroup
	results := make(chan Outcome, 12)
	for i := range 12 {
		e := event
		if i%2 == 1 {
			e.ID = "two"
		}
		wg.Go(func() {
			result, err := s.Process(ctx, e)
			if err != nil {
				t.Error(err)
			}
			results <- result
		})
	}
	wg.Wait()
	close(results)
	counts := map[Outcome]int{}
	for r := range results {
		counts[r]++
	}
	if counts[Applied] != 1 || counts[Rejected] != 1 || counts[Duplicate] != 10 {
		t.Fatal(counts)
	}
}

func TestRollbackAndRetry(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()
	e := tracking.Event{ID: "x", OrderID: uuid.NewString(), Type: tracking.EventReceived, OccurredAt: time.Now().UTC()}
	if _, err := s.DB.Exec(ctx, "ALTER TABLE tracking_events ADD CONSTRAINT broken CHECK(false)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Process(ctx, e); err == nil {
		t.Fatal("expected insert failure")
	}
	if h, err := s.History(ctx, e.OrderID); err != nil || len(h) != 0 {
		t.Fatal(h, err)
	}
	if _, err := s.DB.Exec(ctx, "ALTER TABLE tracking_events DROP CONSTRAINT broken"); err != nil {
		t.Fatal(err)
	}
	if result, err := s.Process(ctx, e); err != nil || result != Applied {
		t.Fatal(result, err)
	}
}
