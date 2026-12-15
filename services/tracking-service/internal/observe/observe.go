package observe

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	prom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type Metrics struct {
	Handler  http.Handler
	Shutdown func(context.Context) error
	events   metric.Int64Counter
	duration metric.Float64Histogram
}

func Start(ctx context.Context, exportTraces bool) (*Metrics, error) {
	registry := prometheus.NewRegistry()
	exporter, err := prom.New(prom.WithRegisterer(registry))
	if err != nil {
		return nil, err
	}
	res := resource.NewSchemaless(attribute.String("service.name", "tracking-service"))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter), sdkmetric.WithResource(res))
	meter := mp.Meter("tracking")
	count, err := meter.Int64Counter("tracking_events")
	if err != nil {
		return nil, err
	}
	latency, err := meter.Float64Histogram("tracking_processing_seconds",
		metric.WithExplicitBucketBoundaries(.001, .005, .01, .025, .05, .1, .25, .5, 1, 2, 5, 10, 20))
	if err != nil {
		return nil, err
	}
	opts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if exportTraces {
		ex, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, err
		}
		opts = append(opts, sdktrace.WithBatcher(ex))
	}
	tp := sdktrace.NewTracerProvider(opts...)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return &Metrics{Handler: promhttp.HandlerFor(registry, promhttp.HandlerOpts{}), events: count, duration: latency,
		Shutdown: func(ctx context.Context) error { return errors.Join(mp.Shutdown(ctx), tp.Shutdown(ctx)) }}, nil
}

func (m *Metrics) Record(ctx context.Context, stage, outcome string, start time.Time) {
	labels := metric.WithAttributes(attribute.String("stage", stage), attribute.String("outcome", outcome))
	m.events.Add(ctx, 1, labels)
	m.duration.Record(ctx, time.Since(start).Seconds(), labels)
}
