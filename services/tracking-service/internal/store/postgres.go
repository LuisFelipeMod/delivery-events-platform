package store

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/tracking"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed 001_tracking.sql
var schema string

type Store struct{ DB *pgxpool.Pool }

func (s Store) Migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(301, 0)"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, schema)
		return err
	})
}

type reader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// One statement gives the API a consistent snapshot. At most three rows can be applied.
func history(ctx context.Context, db reader, id string) ([]tracking.Change, error) {
	rows, err := db.Query(ctx, `SELECT event_id, status, occurred_at FROM tracking_events
  WHERE order_id=$1 AND sequence IS NOT NULL ORDER BY sequence`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (tracking.Change, error) {
		var c tracking.Change
		var ts string
		if err := row.Scan(&c.EventID, &c.Status, &ts); err != nil {
			return c, err
		}
		c.OccurredAt, err = time.Parse(time.RFC3339Nano, ts)
		return c, err
	})
}

func (s Store) History(ctx context.Context, id string) ([]tracking.Change, error) {
	return history(ctx, s.DB, id)
}

func receipt(ctx context.Context, tx pgx.Tx, eventID string) (*tracking.Receipt, error) {
	var r tracking.Receipt
	var ts string
	var rejected bool
	r.Event.ID = eventID
	err := tx.QueryRow(ctx, `SELECT order_id::text,event_type,occurred_at,rejection IS NOT NULL
   FROM tracking_events WHERE event_id=$1`, eventID).Scan(&r.Event.OrderID, &r.Event.Type, &ts, &rejected)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.Event.OccurredAt, err = time.Parse(time.RFC3339Nano, ts)
	if rejected {
		r.Rejection = tracking.ErrInvalidTransition
	}
	return &r, err
}

type Outcome string

const (
	Applied   Outcome = "applied"
	Duplicate Outcome = "duplicate"
	Rejected  Outcome = "rejected"
	Conflict  Outcome = "conflict"
)

func (s Store) Process(ctx context.Context, e tracking.Event) (Outcome, error) {
	var outcome Outcome
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Acquire in this order even when two orders claim the same ID. Separate
		// namespaces prevent a lock cycle between order and event IDs.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(302,hashtext($1))", e.ID); err != nil {
			return err
		}
		prior, err := receipt(ctx, tx, e.ID)
		if err != nil {
			return err
		}
		var changes []tracking.Change
		if prior == nil {
			if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(303,hashtext($1))", e.OrderID); err != nil {
				return err
			}
			changes, err = history(ctx, tx, e.OrderID)
			if err != nil {
				return err
			}
		}
		delivery := tracking.Restore(e.OrderID, changes)
		result, err := delivery.Apply(e, prior)
		// Canonical text preserves nanoseconds across replays (SQL timestamps round).
		ts := e.OccurredAt.UTC().Format(time.RFC3339Nano)
		if errors.Is(err, tracking.ErrConflict) {
			outcome = Conflict
			_, err = tx.Exec(ctx, `INSERT INTO tracking_conflicts(event_id,order_id,event_type,occurred_at)
    VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, e.ID, e.OrderID, e.Type, ts)
			return err
		}
		if err != nil {
			return err
		}
		if prior != nil {
			outcome = Duplicate
			return nil
		}
		if result.Rejection != nil {
			outcome = Rejected
			_, err = tx.Exec(ctx, `INSERT INTO tracking_events(event_id,order_id,event_type,occurred_at,rejection)
    VALUES ($1,$2,$3,$4,$5)`, e.ID, e.OrderID, e.Type, ts, result.Rejection.Error())
			return err
		}
		outcome = Applied
		_, err = tx.Exec(ctx, `INSERT INTO tracking_events(event_id,order_id,event_type,occurred_at,sequence,status)
   VALUES ($1,$2,$3,$4,$5,$6)`, e.ID, e.OrderID, e.Type, ts, len(changes)+1, delivery.Status())
		return err
	})
	if err != nil {
		return "", err
	}
	return outcome, nil
}
