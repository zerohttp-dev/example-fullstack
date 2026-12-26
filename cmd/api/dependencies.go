package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	otlplog "go.zerohttp.dev/contrib/log/otel/otlp/v2"
	otlpmetrics "go.zerohttp.dev/contrib/metrics/otel/otlp/v2"
	otelregistry "go.zerohttp.dev/contrib/metrics/otel/registry/v2"
	otelmetrics "go.zerohttp.dev/contrib/metrics/otel/v2"
	redisratelimit "go.zerohttp.dev/contrib/middleware/ratelimit/redis/v2"
	zcotlp "go.zerohttp.dev/contrib/middleware/tracer/otel/otlp/v2"
	oteltracer "go.zerohttp.dev/contrib/middleware/tracer/otel/v2"
	zlog "go.zerohttp.dev/zerohttp/v2/log"
	zhmetrics "go.zerohttp.dev/zerohttp/v2/metrics"

	"go.zerohttp.dev/example-fullstack/internal/api"
	"go.zerohttp.dev/example-fullstack/internal/auth"
	"go.zerohttp.dev/example-fullstack/internal/config"
	"go.zerohttp.dev/example-fullstack/internal/store"
)

// newDependencies wires structured logging, the optional Redis-backed stores,
// the MongoDB data store, and the OpenTelemetry logs, metrics, and traces
// pipelines. Without FULLSTACK_OTEL_ENABLED, logs still go to stdout as JSON
// with trace fields when a request has an active span, and no external
// exporters are created. The returned close function owns the Redis client,
// the MongoDB client, and the OpenTelemetry providers; it is nil when none of
// them is configured.
func newDependencies(ctx context.Context, cfg config.Config) (api.Options, func() error, error) {
	stdout := zlog.NewTraceHandler(
		slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}),
		zlog.WithTraceContextExtractor(oteltracer.TraceContextFromContext),
	)
	opts := api.Options{Logger: slog.New(stdout)}
	var closers []func() error

	closeAll := func() error {
		errs := make([]error, 0, len(closers))
		for _, close := range closers {
			errs = append(errs, close())
		}
		return errors.Join(errs...)
	}
	// fail closes anything already opened before returning the error.
	fail := func(err error) (api.Options, func() error, error) {
		_ = closeAll()
		return api.Options{}, nil, err
	}

	if cfg.MongoURL != "" {
		mongo, err := store.NewMongo(ctx, cfg.MongoURL, cfg.MongoDatabase)
		if err != nil {
			return fail(err)
		}
		opts.DataStore = mongo
		closers = append(closers, func() error {
			return mongo.Close(context.WithoutCancel(ctx))
		})
	}

	if cfg.OTel.Enabled {
		if err := setupObservability(ctx, cfg, &opts, &closers); err != nil {
			return fail(err)
		}
	}

	if cfg.RedisURL != "" {
		client, err := auth.NewRedisClient(cfg.RedisURL)
		if err != nil {
			return fail(err)
		}

		opts.PublicRateLimitStore = redisratelimit.New(client, redisratelimit.Config{
			KeyPrefix: cfg.RedisKeyPrefix + "ratelimit:api:",
		})
		opts.RateLimitStore = redisratelimit.New(client, redisratelimit.Config{
			KeyPrefix: cfg.RedisKeyPrefix + "ratelimit:auth:",
		})
		opts.Revocation = auth.NewRedisRevocation(client, cfg.RedisKeyPrefix)
		opts.RedisPing = func(ctx context.Context) error {
			return client.Ping(ctx).Err()
		}
		closers = append(closers, client.Close)
	}

	if len(closers) == 0 {
		return opts, nil, nil
	}
	return opts, closeAll, nil
}

// setupObservability builds the OTLP log, trace, and metric pipelines and
// installs them in opts. Callers own the appended closers.
func setupObservability(ctx context.Context, cfg config.Config, opts *api.Options, closers *[]func() error) error {
	protocol, err := normalizeProtocol(cfg.OTel.Protocol)
	if err != nil {
		return err
	}

	resourceAttrs := []attribute.KeyValue{
		attribute.String("service.instance.id", instanceID()),
	}

	stdout := opts.Logger.Handler()
	logHandler, shutdownLogs, err := newLogHandler(ctx, protocol, otlplog.Config{
		ServiceName:        cfg.OTel.ServiceName,
		Endpoint:           cfg.OTel.Endpoint,
		Insecure:           cfg.OTel.Insecure,
		MinLevel:           slog.LevelInfo,
		ExportInterval:     cfg.OTel.ExportInterval,
		ResourceAttributes: resourceAttrs,
	})
	if err != nil {
		return err
	}
	*closers = append(*closers, shutdownCloser(shutdownLogs))
	opts.Logger = slog.New(zlog.NewFanoutHandler(logHandler, stdout))

	tracerImpl, shutdownTraces, err := newTracer(ctx, protocol, zcotlp.Config{
		ServiceName:        cfg.OTel.ServiceName,
		Endpoint:           cfg.OTel.Endpoint,
		Insecure:           cfg.OTel.Insecure,
		BatchTimeout:       cfg.OTel.ExportInterval,
		ResourceAttributes: resourceAttrs,
	})
	if err != nil {
		return err
	}
	opts.Tracer = tracerImpl
	*closers = append(*closers, shutdownCloser(shutdownTraces))

	provider, err := newMetricsProvider(ctx, protocol, otlpmetrics.Config{
		ServiceName:        cfg.OTel.ServiceName,
		Endpoint:           cfg.OTel.Endpoint,
		Insecure:           cfg.OTel.Insecure,
		Interval:           cfg.OTel.ExportInterval,
		ResourceAttributes: resourceAttrs,
	})
	if err != nil {
		return err
	}
	*closers = append(*closers, shutdownCloser(provider.Shutdown))

	observer, err := otelmetrics.NewObserver(otelmetrics.Config{
		MeterProvider:        provider.MeterProvider,
		RecordBodySize:       true,
		RecordActiveRequests: true,
	})
	if err != nil {
		return err
	}
	opts.MetricsObserver = observer

	registry, err := otelregistry.NewRegistry(otelregistry.RegistryConfig{
		MeterProvider: provider.MeterProvider,
		Reader:        provider.Reader,
		Ignore:        zhmetrics.BuiltinHTTPMetricNames(),
	})
	if err != nil {
		return err
	}
	opts.MetricsRegistry = registry
	return nil
}

// shutdownCloser adapts an OpenTelemetry shutdown function to a synchronous
// closer with a bounded timeout.
func shutdownCloser(fn func(context.Context) error) func() error {
	return func() error {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return fn(shutdownCtx)
	}
}

// instanceID identifies this process in the service.instance.id resource
// attribute. Values are promoted to the Prometheus instance label, which the
// Grafana RED dashboards filter on.
func instanceID() string {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return fmt.Sprintf("pid-%d", os.Getpid())
	}
	return hostname
}

// normalizeProtocol returns the OTLP transport name or an error for unknown
// protocols.
func normalizeProtocol(protocol string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "", "grpc":
		return "grpc", nil
	case "http":
		return "http", nil
	default:
		return "", fmt.Errorf("unsupported OTel protocol %q (use grpc or http)", protocol)
	}
}

func newLogHandler(ctx context.Context, protocol string, cfg otlplog.Config) (slog.Handler, func(context.Context) error, error) {
	if protocol == "http" {
		return otlplog.NewHTTP(ctx, cfg)
	}
	return otlplog.NewGRPC(ctx, cfg)
}

func newTracer(ctx context.Context, protocol string, cfg zcotlp.Config) (*oteltracer.Tracer, func(context.Context) error, error) {
	if protocol == "http" {
		return zcotlp.NewHTTP(ctx, cfg)
	}
	return zcotlp.NewGRPC(ctx, cfg)
}

func newMetricsProvider(ctx context.Context, protocol string, cfg otlpmetrics.Config) (*otlpmetrics.Provider, error) {
	if protocol == "http" {
		return otlpmetrics.NewHTTP(ctx, cfg)
	}
	return otlpmetrics.NewGRPC(ctx, cfg)
}
