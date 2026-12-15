package main

import "testing"

func TestRequireRuntimeConfig(t *testing.T) {
	for _, key := range []string{"DATABASE_URL", "SQS_QUEUE_URL", "KAFKA_BROKERS"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/tracking")
			t.Setenv("SQS_QUEUE_URL", "http://localhost/queue")
			t.Setenv("KAFKA_BROKERS", "localhost:9092")
			t.Setenv(key, "")
			if err := run(t.Context()); err == nil || err.Error() != "DATABASE_URL, SQS_QUEUE_URL and KAFKA_BROKERS are required" {
				t.Fatalf("missing %s: %v", key, err)
			}
		})
	}
}
