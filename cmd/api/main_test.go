package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"go.zerohttp.dev/zerohttp/v2/zhtest"

	"go.zerohttp.dev/example-fullstack/internal/config"
)

func testConfig() config.Config {
	return config.Config{
		Addr:            "localhost:0",
		JWTSecret:       config.DevelopmentJWTSecret,
		CSRFKey:         config.DevelopmentCSRFKey,
		AccessTokenTTL:  config.DefaultAccessTokenTTL,
		RefreshTokenTTL: config.DefaultRefreshTokenTTL,
		SecureCookies:   false,
		DevMode:         true,
		CompressEnabled: true,
		MetricsEnabled:  false,
	}
}

func TestNewDependenciesRedisMiniredis(t *testing.T) {
	mr := miniredis.RunT(t)
	cfg := testConfig()
	cfg.RedisURL = "redis://" + mr.Addr()
	cfg.RedisKeyPrefix = "test:"

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	zhtest.AssertNoError(t, err)
	zhtest.AssertNotNil(t, opts.Revocation)
	zhtest.AssertNotNil(t, opts.RateLimitStore)
	zhtest.AssertNotNil(t, opts.PublicRateLimitStore)
	zhtest.AssertNotNil(t, opts.RedisPing)
	zhtest.AssertNotNil(t, closeDeps)

	ctx := context.Background()
	zhtest.AssertNoError(t, opts.RedisPing(ctx))
	zhtest.AssertNoError(t, closeDeps())
	if err := opts.RedisPing(ctx); err == nil {
		t.Fatal("RedisPing succeeded after the client was closed")
	}
}

func TestNewDependenciesRedisUnreachable(t *testing.T) {
	cfg := testConfig()
	cfg.RedisURL = "redis://127.0.0.1:1"

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected Redis connection error")
	}
	zhtest.AssertNil(t, closeDeps)
}

func TestNewDependenciesMongoInvalidURL(t *testing.T) {
	cfg := testConfig()
	cfg.MongoURL = "://not-a-mongo-url"

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected MongoDB URL error")
	}
	zhtest.AssertNil(t, closeDeps)
}

func TestNewDependenciesTracerError(t *testing.T) {
	cfg := testConfig()
	cfg.TracerEnabled = true

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected tracer configuration error")
	}
	zhtest.AssertNil(t, closeDeps)
}

func TestNewDependenciesTracerEnabled(t *testing.T) {
	cfg := testConfig()
	cfg.TracerEnabled = true
	cfg.TracerServiceName = "fullstack-test"
	cfg.TracerEndpoint = "127.0.0.1:1"

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	zhtest.AssertNoError(t, err)
	zhtest.AssertNotNil(t, opts.Tracer)
	zhtest.AssertNotNil(t, closeDeps)
	zhtest.AssertNoError(t, closeDeps())
}

func TestNewApp(t *testing.T) {
	cfg := testConfig()

	app, closeDeps, err := newApp(context.Background(), cfg)
	zhtest.AssertNoError(t, err)
	zhtest.AssertNotNil(t, app)
	zhtest.AssertNil(t, closeDeps)

	for _, path := range []string{"/livez", "/readyz", "/startupz"} {
		w := zhtest.Serve(app, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
		zhtest.AssertWith(t, w).IsSuccess()
	}

	w := zhtest.Serve(app, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/openapi.json", nil))
	zhtest.AssertWith(t, w).
		IsSuccess().
		JSONPathExists("openapi")

	w = zhtest.Serve(app, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/csrf", nil))
	zhtest.AssertWith(t, w).IsSuccess()
	if w.Header().Get("X-CSRF-Token") == "" {
		t.Fatal("CSRF endpoint returned no token")
	}
}

func TestNewAppPprofEnabled(t *testing.T) {
	cfg := testConfig()
	cfg.PprofEnabled = true
	cfg.PprofUsername = "admin"
	cfg.PprofPassword = "secret"

	app, closeDeps, err := newApp(context.Background(), cfg)
	zhtest.AssertNoError(t, err)
	zhtest.AssertNil(t, closeDeps)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/debug/pprof/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	w := zhtest.Serve(app, req)
	zhtest.AssertWith(t, w).Status(http.StatusUnauthorized)

	req = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/debug/pprof/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.SetBasicAuth("admin", "secret")
	w = zhtest.Serve(app, req)
	zhtest.AssertWith(t, w).IsSuccess()
}

func TestNewAppDependencyError(t *testing.T) {
	cfg := testConfig()
	cfg.TracerEnabled = true

	_, closeDeps, err := newApp(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "dependencies:") {
		t.Fatalf("error %q does not name the dependency stage", err)
	}
	zhtest.AssertNil(t, closeDeps)
}

// fakeServer is an appServer whose Start blocks until Shutdown is called.
type fakeServer struct {
	startErr    error
	shutdownErr error
	started     chan struct{}
	release     chan struct{}
	shutdowns   chan struct{}
	once        sync.Once
}

func newFakeServer(startErr, shutdownErr error) *fakeServer {
	return &fakeServer{
		startErr:    startErr,
		shutdownErr: shutdownErr,
		started:     make(chan struct{}),
		release:     make(chan struct{}),
		shutdowns:   make(chan struct{}),
	}
}

func (f *fakeServer) Start(context.Context) error {
	close(f.started)
	if f.startErr != nil {
		return f.startErr
	}
	<-f.release
	return nil
}

func (f *fakeServer) Shutdown(context.Context) error {
	f.once.Do(func() {
		close(f.shutdowns)
		close(f.release)
	})
	return f.shutdownErr
}

func TestServeStartError(t *testing.T) {
	wantErr := errors.New("listen failed")
	closeErr := errors.New("close failed")
	app := newFakeServer(wantErr, nil)

	err := serve(context.Background(), app, func() error { return closeErr }, time.Second)

	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if !errors.Is(err, closeErr) {
		t.Fatalf("expected %v, got %v", closeErr, err)
	}
}

func TestServeShutdownOnContextCancel(t *testing.T) {
	app := newFakeServer(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	closeCalls := 0
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, app, func() error {
			closeCalls++
			return nil
		}, time.Second)
	}()

	<-app.started
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serve did not return after cancellation")
	}

	select {
	case <-app.shutdowns:
	default:
		t.Fatal("server was not shut down")
	}
	if closeCalls != 1 {
		t.Fatalf("closeDeps calls = %d, want 1", closeCalls)
	}
}

func TestServeShutdownError(t *testing.T) {
	wantErr := errors.New("shutdown failed")
	app := newFakeServer(nil, wantErr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- serve(ctx, app, nil, time.Second) }()

	<-app.started
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected %v, got %v", wantErr, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("serve did not return after cancellation")
	}
}

// captureLog runs fn and returns everything written to the standard logger.
func captureLog(t *testing.T, fn func()) string {
	t.Helper()

	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	fn()
	return buf.String()
}

func TestLogStartupAllFeatures(t *testing.T) {
	cfg := testConfig()
	cfg.TrustProxyHeaders = true
	cfg.MongoURL = "mongodb://localhost:27017"
	cfg.RedisURL = "redis://localhost:6379"
	cfg.TracerEnabled = true
	cfg.TracerServiceName = "fullstack"
	cfg.TracerEndpoint = "localhost:4317"
	cfg.TracerInsecure = true
	cfg.MetricsEnabled = true
	cfg.MetricsAddr = "localhost:9090"
	cfg.PprofEnabled = true

	out := captureLog(t, func() { logStartup(cfg) })

	for _, want := range []string{
		"development mode",
		"TRUST_PROXY_HEADERS",
		"MongoDB-backed data store enabled",
		"Redis-backed token revocation",
		"tracing enabled",
		"Prometheus metrics enabled",
		"pprof profiling enabled",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log output does not contain %q:\n%s", want, out)
		}
	}
}

func TestLogStartupInsecureCookiesOutsideDev(t *testing.T) {
	cfg := testConfig()
	cfg.DevMode = false
	cfg.SecureCookies = false

	out := captureLog(t, func() { logStartup(cfg) })

	if !strings.Contains(out, "SECURE_COOKIES is false") {
		t.Errorf("missing secure-cookie warning:\n%s", out)
	}
	if strings.Contains(out, "development mode") {
		t.Errorf("non-development config logged development mode:\n%s", out)
	}
}

func TestLogStartupQuietDefaults(t *testing.T) {
	cfg := testConfig()
	cfg.DevMode = false
	cfg.SecureCookies = true

	out := captureLog(t, func() { logStartup(cfg) })

	if out != "" {
		t.Errorf("expected no startup logging, got:\n%s", out)
	}
}
