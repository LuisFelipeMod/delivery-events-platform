package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/observe"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/store"
	"github.com/LuisFelipeMod/delivery-events-platform/services/tracking-service/internal/transport"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		slog.Error("tracking stopped", "stage", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	dbURL, queueURL := os.Getenv("DATABASE_URL"), os.Getenv("SQS_QUEUE_URL")
	if dbURL == "" || queueURL == "" || os.Getenv("KAFKA_BROKERS") == "" {
		return errors.New("DATABASE_URL, SQS_QUEUE_URL and KAFKA_BROKERS are required")
	}
	brokers := strings.Split(os.Getenv("KAFKA_BROKERS"), ",")
	group := os.Getenv("KAFKA_GROUP")
	if group == "" {
		group = "tracking-v1"
	}
	addr := os.Getenv("TRACKING_ADDR")
	if addr == "" {
		addr = ":8081"
	}
	metrics, err := observe.Start(ctx, os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "")
	if err != nil {
		return errors.New("telemetry setup failed")
	}
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		metrics.Shutdown(shutdown)
	}()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	db := store.Store{DB: pool}
	startup, cancelStartup := context.WithTimeout(ctx, 20*time.Second)
	err = db.Migrate(startup)
	cancelStartup()
	if err != nil {
		return errors.New("database migration failed")
	}
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return errors.New("AWS configuration failed")
	}
	producer, err := transport.Producer(brokers)
	if err != nil {
		return errors.New("producer setup failed")
	}
	defer producer.Close()
	publish := transport.Send(producer)
	queue := transport.Queue{Client: sqs.NewFromConfig(cfg), URL: queueURL, Publish: publish, Record: metrics.Record}
	consumer := transport.Consumer{Process: db.Process, Publish: publish, Record: metrics.Record}
	workers, ctx := errgroup.WithContext(ctx)
	serve(workers, ctx, addr, transport.Handler(db, metrics.Handler))
	if demoAddr := os.Getenv("TRACKING_DEMO_ADDR"); demoAddr != "" {
		demo := &transport.Demo{DB: db, Publish: publish, PingKafka: producer.Ping, PingPostgres: pool.Ping}
		consumer.Committed = demo.Committed
		serve(workers, ctx, demoAddr, demo.Handler())
	}
	workers.Go(func() error { return queue.Run(ctx) })
	workers.Go(func() error { return consumer.Run(ctx, brokers, group) })
	return workers.Wait()
}

func serve(workers *errgroup.Group, ctx context.Context, addr string, handler http.Handler) {
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 16 * time.Second, IdleTimeout: 60 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	workers.Go(func() error {
		slog.Info("starting HTTP listener", "address", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return errors.New("HTTP listener failed")
		}
		return nil
	})
	workers.Go(func() error {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	})
}
