package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	logspb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	"go.zerohttp.dev/zerohttp/v2/zhtest"
	"google.golang.org/grpc"

	"go.zerohttp.dev/example-fullstack/internal/config"
)

func testConfig() config.Config {
	return config.Config{
		BindAddr:            "localhost:0",
		JWTSecret:           config.DevelopmentJWTSecret,
		CSRFKey:             config.DevelopmentCSRFKey,
		AccessTokenTTL:      config.DefaultAccessTokenTTL,
		RefreshTokenTTL:     config.DefaultRefreshTokenTTL,
		SecureCookies:       false,
		DevMode:             true,
		CompressEnabled:     true,
		MaxRequestBodyBytes: config.DefaultMaxRequestBodyBytes,
		ShutdownTimeout:     config.DefaultShutdownTimeout,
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

func TestNewDependenciesOTelConfigError(t *testing.T) {
	cfg := testConfig()
	cfg.OTel.Enabled = true

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected OTel configuration error")
	}
	zhtest.AssertNil(t, closeDeps)
}

func TestNewDependenciesOTelUnsupportedProtocol(t *testing.T) {
	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.ServiceName = "fullstack-test"
	cfg.OTel.Protocol = "udp"

	_, closeDeps, err := newDependencies(context.Background(), cfg)
	if err == nil {
		t.Fatal("expected unsupported protocol error")
	}
	zhtest.AssertNil(t, closeDeps)
}

func TestNewDependenciesOTelHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.ServiceName = "fullstack-test"
	cfg.OTel.Protocol = "http"
	cfg.OTel.Endpoint = strings.TrimPrefix(server.URL, "http://")
	cfg.OTel.ExportInterval = 100 * time.Millisecond
	cfg.OTel.Insecure = true

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	zhtest.AssertNoError(t, err)
	zhtest.AssertNotNil(t, opts.Logger)
	zhtest.AssertNotNil(t, opts.Tracer)
	zhtest.AssertNotNil(t, opts.MetricsObserver)
	zhtest.AssertNotNil(t, opts.MetricsRegistry)
	zhtest.AssertNotNil(t, closeDeps)
	zhtest.AssertNoError(t, closeDeps())
}

func TestNewDependenciesOTelEnabled(t *testing.T) {
	endpoint, _ := startOTLPCollector(t)
	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.ServiceName = "fullstack-test"
	cfg.OTel.Endpoint = endpoint
	cfg.OTel.ExportInterval = 100 * time.Millisecond
	cfg.OTel.Insecure = true

	opts, closeDeps, err := newDependencies(context.Background(), cfg)
	zhtest.AssertNoError(t, err)
	zhtest.AssertNotNil(t, opts.Logger)
	zhtest.AssertNotNil(t, opts.Tracer)
	zhtest.AssertNotNil(t, opts.MetricsObserver)
	zhtest.AssertNotNil(t, opts.MetricsRegistry)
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
	cfg.OTel.Enabled = true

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
	app := newFakeServer(wantErr, nil)

	err := serve(context.Background(), app, time.Second)

	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

func TestServeShutdownOnContextCancel(t *testing.T) {
	app := newFakeServer(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, app, time.Second)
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
}

func isolateRunConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	oldArgs := os.Args
	t.Cleanup(func() { os.Args = oldArgs })
	os.Args = []string{config.AppName}

	prefix := strings.ToUpper(config.AppName) + "_"
	for _, key := range []string{
		"CONFIG", "SERVER_BIND_ADDR", "SERVER_DEV_MODE", "SERVER_SECURE_COOKIES",
		"SERVER_TRUST_PROXY_HEADERS", "SERVER_COMPRESS_ENABLED", "SERVER_MAX_REQUEST_BODY_BYTES", "SERVER_SHUTDOWN_TIMEOUT",
		"AUTH_JWT_SECRET", "AUTH_CSRF_KEY", "AUTH_ACCESS_TOKEN_TTL", "AUTH_REFRESH_TOKEN_TTL",
		"REDIS_URL", "REDIS_KEY_PREFIX", "MONGO_URL", "MONGO_DATABASE",
		"OTEL_ENABLED", "OTEL_SERVICE_NAME", "OTEL_PROTOCOL", "OTEL_ENDPOINT",
		"OTEL_EXPORT_INTERVAL", "OTEL_INSECURE",
		"RATE_LIMIT_PUBLIC_RATE", "RATE_LIMIT_PUBLIC_WINDOW",
		"RATE_LIMIT_AUTH_RATE", "RATE_LIMIT_AUTH_WINDOW",
		"PPROF_ENABLED", "PPROF_USERNAME", "PPROF_PASSWORD",
	} {
		t.Setenv(prefix+key, "")
	}
	t.Setenv(prefix+"SERVER_BIND_ADDR", "localhost:0")
}

func TestRunServesUntilCanceled(t *testing.T) {
	isolateRunConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
}

func TestServeShutdownError(t *testing.T) {
	wantErr := errors.New("shutdown failed")
	app := newFakeServer(nil, wantErr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- serve(ctx, app, time.Second) }()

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
	cfg.OTel.Enabled = true
	cfg.OTel.ServiceName = "fullstack"
	cfg.OTel.Protocol = "http"
	cfg.OTel.Endpoint = "localhost:4317"
	cfg.OTel.ExportInterval = 5 * time.Second
	cfg.OTel.Insecure = true
	cfg.PprofEnabled = true

	out := captureLog(t, func() { logStartup(cfg) })

	for _, want := range []string{
		"development mode",
		"TRUST_PROXY_HEADERS",
		"MongoDB-backed data store enabled",
		"Redis-backed token revocation",
		"OpenTelemetry enabled",
		"protocol=http",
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

type otlpCollector struct {
	mu      sync.Mutex
	metrics []*metricspb.ExportMetricsServiceRequest
	logs    []*logspb.ExportLogsServiceRequest
	traces  []*tracepb.ExportTraceServiceRequest
}

type otlpMetricsServer struct {
	metricspb.UnimplementedMetricsServiceServer
	collector *otlpCollector
}

func (s *otlpMetricsServer) Export(_ context.Context, req *metricspb.ExportMetricsServiceRequest) (*metricspb.ExportMetricsServiceResponse, error) {
	s.collector.mu.Lock()
	s.collector.metrics = append(s.collector.metrics, req)
	s.collector.mu.Unlock()
	return &metricspb.ExportMetricsServiceResponse{}, nil
}

type otlpLogsServer struct {
	logspb.UnimplementedLogsServiceServer
	collector *otlpCollector
}

func (s *otlpLogsServer) Export(_ context.Context, req *logspb.ExportLogsServiceRequest) (*logspb.ExportLogsServiceResponse, error) {
	s.collector.mu.Lock()
	s.collector.logs = append(s.collector.logs, req)
	s.collector.mu.Unlock()
	return &logspb.ExportLogsServiceResponse{}, nil
}

type otlpTracesServer struct {
	tracepb.UnimplementedTraceServiceServer
	collector *otlpCollector
}

func (s *otlpTracesServer) Export(_ context.Context, req *tracepb.ExportTraceServiceRequest) (*tracepb.ExportTraceServiceResponse, error) {
	s.collector.mu.Lock()
	s.collector.traces = append(s.collector.traces, req)
	s.collector.mu.Unlock()
	return &tracepb.ExportTraceServiceResponse{}, nil
}

func startOTLPCollector(t *testing.T) (string, *otlpCollector) {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	collector := &otlpCollector{}
	srv := grpc.NewServer()
	metricspb.RegisterMetricsServiceServer(srv, &otlpMetricsServer{collector: collector})
	logspb.RegisterLogsServiceServer(srv, &otlpLogsServer{collector: collector})
	tracepb.RegisterTraceServiceServer(srv, &otlpTracesServer{collector: collector})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})
	return lis.Addr().String(), collector
}

func TestObservabilityPipeline(t *testing.T) {
	endpoint, collector := startOTLPCollector(t)
	cfg := testConfig()
	cfg.OTel.Enabled = true
	cfg.OTel.ServiceName = "fullstack-test"
	cfg.OTel.Endpoint = endpoint
	cfg.OTel.ExportInterval = 100 * time.Millisecond
	cfg.OTel.Insecure = true

	app, closeDeps, err := newApp(context.Background(), cfg)
	if err != nil {
		t.Fatalf("newApp: %v", err)
	}
	w := zhtest.Serve(app, zhtest.NewRequest(http.MethodGet, "/api/csrf").Build())
	zhtest.AssertWith(t, w).IsSuccess()
	if closeDeps == nil {
		t.Fatal("expected closer")
	}
	if err := closeDeps(); err != nil {
		t.Fatalf("close dependencies: %v", err)
	}

	collector.mu.Lock()
	defer collector.mu.Unlock()

	instanceIDs := make(map[string]bool)
	spanTraceIDs := make(map[string]bool)
	for _, req := range collector.traces {
		for _, rs := range req.ResourceSpans {
			instanceIDs[instanceIDFrom(rs.Resource.GetAttributes())] = true
			for _, ss := range rs.ScopeSpans {
				for _, span := range ss.Spans {
					spanTraceIDs[string(span.TraceId)] = true
				}
			}
		}
	}
	if len(spanTraceIDs) == 0 {
		t.Fatal("expected exported trace")
	}

	metricNames := make(map[string]bool)
	for _, req := range collector.metrics {
		for _, rm := range req.ResourceMetrics {
			instanceIDs[instanceIDFrom(rm.Resource.GetAttributes())] = true
			for _, sm := range rm.ScopeMetrics {
				for _, m := range sm.Metrics {
					metricNames[m.Name] = true
				}
			}
		}
	}
	if !metricNames["http.server.request.duration"] {
		t.Fatalf("exported metrics = %v, want http.server.request.duration", metricNames)
	}

	correlatedLog := false
	for _, req := range collector.logs {
		for _, rl := range req.ResourceLogs {
			instanceIDs[instanceIDFrom(rl.Resource.GetAttributes())] = true
			for _, sl := range rl.ScopeLogs {
				for _, record := range sl.LogRecords {
					if spanTraceIDs[string(record.TraceId)] {
						correlatedLog = true
					}
				}
			}
		}
	}
	if !correlatedLog {
		t.Fatal("expected exported log record correlated with exported trace")
	}

	if len(instanceIDs) != 1 || instanceIDs[""] {
		t.Fatalf("exported service.instance.id values = %v, want one non-empty value", instanceIDs)
	}
}

func instanceIDFrom(attrs []*commonpb.KeyValue) string {
	for _, attr := range attrs {
		if attr.Key == "service.instance.id" {
			return attr.Value.GetStringValue()
		}
	}
	return ""
}
