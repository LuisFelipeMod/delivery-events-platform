-- Applied rows are also the public history. Rejections have no sequence.
CREATE TABLE IF NOT EXISTS tracking_events (
    event_id text PRIMARY KEY,
    order_id uuid NOT NULL,
    event_type text NOT NULL,
    occurred_at text NOT NULL,
    sequence smallint,
    status text,
    rejection text,
    UNIQUE (order_id, sequence),
    CHECK ((sequence IS NULL AND status IS NULL AND rejection IS NOT NULL)
        OR (sequence IS NOT NULL AND sequence BETWEEN 1 AND 3
            AND status IS NOT NULL AND rejection IS NULL))
);

CREATE TABLE IF NOT EXISTS tracking_conflicts (
    event_id text REFERENCES tracking_events(event_id),
    order_id uuid NOT NULL,
    event_type text NOT NULL,
    occurred_at text NOT NULL,
    PRIMARY KEY (event_id, order_id, event_type, occurred_at)
);
