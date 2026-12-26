package main

import (
	"context"
	"errors"

	redisratelimit "go.zerohttp.dev/contrib/middleware/ratelimit/redis/v2"
	otelstack "go.zerohttp.dev/contrib/observability/otel/v2"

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
	var opts api.Options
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

	stack, err := otelstack.New(ctx, otelstack.Config{
		Enabled:        cfg.OTel.Enabled,
		ServiceName:    cfg.OTel.ServiceName,
		Protocol:       cfg.OTel.Protocol,
		Endpoint:       cfg.OTel.Endpoint,
		Insecure:       cfg.OTel.Insecure,
		ExportInterval: cfg.OTel.ExportInterval,
	})
	if err != nil {
		return fail(err)
	}
	opts.Logger = stack.Logger
	opts.Tracer = stack.Tracer
	opts.MetricsObserver = stack.Observer
	opts.MetricsRegistry = stack.Registry
	if cfg.OTel.Enabled {
		closers = append(closers, stack.Close)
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
