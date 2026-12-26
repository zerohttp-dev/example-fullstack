// Package config loads application configuration from a TOML file,
// environment variables, and command-line flags.
package config

import (
	"bytes"
	"fmt"
	"net"
	"strings"
	"time"

	zcconfig "go.zerohttp.dev/config/v2"
)

// AppName is the application name. It drives the environment prefix, the
// config file search paths, the OpenTelemetry service name, and the OpenAPI title.
const AppName = "fullstack"

// ErrHelp is returned by Load when the user passes --help or -h.
var ErrHelp = zcconfig.ErrHelp

// Config holds the server configuration.
type Config struct {
	// BindAddr is the address the HTTP server listens on.
	BindAddr string

	// JWTSecret is the HS256 signing key. It must be at least 32 bytes.
	JWTSecret []byte

	// CSRFKey is the HMAC key used to sign CSRF tokens. It must be at least
	// 32 bytes and stay stable across restarts.
	CSRFKey []byte

	// AccessTokenTTL is the lifetime of an access token.
	AccessTokenTTL time.Duration

	// RefreshTokenTTL is the lifetime of a refresh token.
	RefreshTokenTTL time.Duration

	// SecureCookies sets the Secure flag on auth cookies. It defaults to true
	// outside development and may be overridden with
	// FULLSTACK_SERVER_SECURE_COOKIES or [server].secure_cookies.
	SecureCookies bool

	// CompressEnabled registers the response compression middleware. Disable it
	// when a reverse proxy or load balancer in front of the app already
	// compresses responses.
	CompressEnabled bool

	// MaxRequestBodyBytes is the largest request body the server accepts.
	MaxRequestBodyBytes int64

	// ShutdownTimeout is how long the server waits for in-flight requests to
	// finish after shutdown starts.
	ShutdownTimeout time.Duration

	// DevMode enables development conveniences: the committed development
	// secrets and the seeded demo account. It defaults to true when BindAddr is a
	// loopback address and false otherwise. Set FULLSTACK_SERVER_DEV_MODE or
	// [server].dev_mode to override.
	DevMode bool

	// TrustProxyHeaders makes the rate limiter key requests by the first
	// X-Forwarded-For address. Only enable this when a trusted reverse proxy
	// overwrites that header; otherwise clients can spoof it.
	TrustProxyHeaders bool

	// RedisURL enables Redis-backed token revocation and rate limiting. When
	// empty, both use in-process memory.
	RedisURL string

	// RedisKeyPrefix is prepended to Redis keys.
	RedisKeyPrefix string

	// MongoURL selects the MongoDB-backed data store. When empty, the server
	// uses the in-memory store.
	MongoURL string

	// MongoDatabase is the database name used with MongoURL.
	MongoDatabase string

	// OTel holds OpenTelemetry export settings shared by logs, metrics, and
	// traces.
	OTel OTelConfig

	// RateLimitPublicRate and RateLimitPublicWindow bound requests to /api/ per
	// client key. Zero uses the default; a negative rate disables the public
	// tier.
	RateLimitPublicRate   int
	RateLimitPublicWindow time.Duration

	// RateLimitAuthRate and RateLimitAuthWindow bound credential-endpoint
	// requests per client key. A non-positive rate uses the default.
	RateLimitAuthRate   int
	RateLimitAuthWindow time.Duration

	// PprofEnabled exposes the Go runtime profiling endpoints under
	// /debug/pprof. Basic auth is on by default; when PprofPassword is empty a
	// password is generated at startup.
	PprofEnabled  bool
	PprofUsername string
	PprofPassword string
}

// fileConfig mirrors the nested TOML structure.
type fileConfig struct {
	Server    serverConfig    `mapstructure:"server"`
	Auth      authConfig      `mapstructure:"auth"`
	Redis     redisConfig     `mapstructure:"redis"`
	Mongo     mongoConfig     `mapstructure:"mongo"`
	OTel      otelConfig      `mapstructure:"otel"`
	RateLimit rateLimitConfig `mapstructure:"rate_limit"`
	Pprof     pprofConfig     `mapstructure:"pprof"`
}

type serverConfig struct {
	BindAddr            string        `mapstructure:"bind_addr" flag:"bind-addr" usage:"HTTP server address"`
	DevMode             bool          `mapstructure:"dev_mode" flag:"dev-mode" usage:"enable development mode"`
	SecureCookies       bool          `mapstructure:"secure_cookies" flag:"secure-cookies" usage:"set the Secure flag on cookies"`
	CompressEnabled     bool          `mapstructure:"compress_enabled" flag:"compress-enabled" usage:"compress responses (disable when a proxy already does)"`
	MaxRequestBodyBytes int64         `mapstructure:"max_request_body_bytes" flag:"max-request-body-bytes" usage:"maximum request body size in bytes"`
	TrustProxyHeaders   bool          `mapstructure:"trust_proxy_headers" flag:"trust-proxy-headers" usage:"key rate limits by X-Forwarded-For"`
	ShutdownTimeout     time.Duration `mapstructure:"shutdown_timeout" flag:"shutdown-timeout" usage:"shutdown timeout"`
}

type authConfig struct {
	JWTSecret       string        `mapstructure:"jwt_secret" flag:"jwt-secret" usage:"HS256 signing key"`
	CSRFKey         string        `mapstructure:"csrf_key" flag:"csrf-key" usage:"CSRF HMAC key"`
	AccessTokenTTL  time.Duration `mapstructure:"access_token_ttl" flag:"access-token-ttl" usage:"access token lifetime"`
	RefreshTokenTTL time.Duration `mapstructure:"refresh_token_ttl" flag:"refresh-token-ttl" usage:"refresh token lifetime"`
}

type redisConfig struct {
	URL       string `mapstructure:"url" flag:"redis-url" usage:"Redis URL for shared revocation and rate limiting"`
	KeyPrefix string `mapstructure:"key_prefix" flag:"redis-key-prefix" usage:"prefix for Redis keys"`
}

type mongoConfig struct {
	URL      string `mapstructure:"url" flag:"mongo-url" usage:"MongoDB URL; enables the MongoDB data store"`
	Database string `mapstructure:"database" flag:"mongo-database" usage:"MongoDB database name"`
}

// OTelConfig holds OpenTelemetry export settings shared by logs, metrics,
// and traces.
type OTelConfig struct {
	// Enabled exports logs, metrics, and traces over OTLP.
	Enabled bool

	// ServiceName is the service.name reported with telemetry.
	ServiceName string

	// Protocol is the OTLP transport, "grpc" or "http".
	Protocol string

	// Endpoint is the OTLP collector address.
	Endpoint string

	// ExportInterval is how often batched logs, metrics, and traces are
	// exported. Zero uses the SDK defaults for each signal.
	ExportInterval time.Duration

	// Insecure disables TLS for the OTLP connection.
	Insecure bool
}

type otelConfig struct {
	Enabled        bool          `mapstructure:"enabled" flag:"otel-enabled" usage:"enable OpenTelemetry logs, metrics, and traces"`
	ServiceName    string        `mapstructure:"service_name" flag:"otel-service-name" usage:"OpenTelemetry service name"`
	Protocol       string        `mapstructure:"protocol" flag:"otel-protocol" usage:"OTLP protocol (grpc or http)"`
	Endpoint       string        `mapstructure:"endpoint" flag:"otel-endpoint" usage:"OTLP collector address"`
	ExportInterval time.Duration `mapstructure:"export_interval" flag:"otel-export-interval" usage:"telemetry export interval"`
	Insecure       bool          `mapstructure:"insecure" flag:"otel-insecure" usage:"disable TLS for OTLP"`
}

type rateLimitConfig struct {
	PublicRate   int           `mapstructure:"public_rate" flag:"rate-limit-public-rate" usage:"requests per window to /api/ (0 uses the default)"`
	PublicWindow time.Duration `mapstructure:"public_window" flag:"rate-limit-public-window" usage:"public rate limit window"`
	AuthRate     int           `mapstructure:"auth_rate" flag:"rate-limit-auth-rate" usage:"requests per window to credential endpoints"`
	AuthWindow   time.Duration `mapstructure:"auth_window" flag:"rate-limit-auth-window" usage:"credential rate limit window"`
}

type pprofConfig struct {
	Enabled  bool   `mapstructure:"enabled" flag:"pprof-enabled" usage:"expose /debug/pprof"`
	Username string `mapstructure:"username" flag:"pprof-username" usage:"pprof basic auth username"`
	Password string `mapstructure:"password" flag:"pprof-password" usage:"pprof basic auth password"`
}

// DevelopmentJWTSecret and DevelopmentCSRFKey are used in development when the
// corresponding environment variables are unset. Outside development the
// server refuses to start with them.
var (
	DevelopmentJWTSecret = []byte("development-jwt-secret-change-me-please")
	DevelopmentCSRFKey   = []byte("development-csrf-key-change-me-please")
)

// Default token lifetimes and settings.
const (
	DefaultBindAddr            = "localhost:8080"
	DefaultMaxRequestBodyBytes = 1 << 20
	DefaultShutdownTimeout     = 30 * time.Second
	DefaultAccessTokenTTL      = 15 * time.Minute
	DefaultRefreshTokenTTL     = 7 * 24 * time.Hour
	DefaultRedisKeyPrefix      = "zerohttp-example-fullstack:"
	DefaultMongoDatabase       = "zerohttp-example-fullstack"
	DefaultOTelService         = AppName
	DefaultOTelProtocol        = "grpc"
	DefaultOTelEndpoint        = "localhost:4317"
	DefaultOTelExportInterval  = 5 * time.Second
	DefaultPublicRateLimit     = 600
	DefaultAuthRateLimit       = 60
	DefaultRateWindow          = time.Minute
)

// Load reads configuration from a TOML file, environment variables, and
// command-line flags, in that order of increasing priority.
//
// The config file is selected by --config, then FULLSTACK_CONFIG, then a
// config.toml found in ., /etc/fullstack/, or $HOME/.config/fullstack.
//
// Environment variables use the FULLSTACK_ prefix and the dotted config path
// with dots replaced by underscores, for example FULLSTACK_SERVER_BIND_ADDR.
func Load() (Config, error) {
	fc := defaultFileConfig()

	// The shipped config files are public templates and are commonly copied or
	// mounted with mode 0644. Production services should keep the default
	// permission check and restrict their config file.
	loader := zcconfig.New(AppName, zcconfig.WithoutConfigFilePermissionCheck())
	if err := loader.Register(&fc); err != nil {
		return Config{}, fmt.Errorf("register config: %w", err)
	}
	if err := loader.Load(); err != nil {
		return Config{}, err
	}
	if err := loader.Unmarshal(&fc); err != nil {
		return Config{}, err
	}

	cfg := Config{
		BindAddr:            fc.Server.BindAddr,
		JWTSecret:           []byte(fc.Auth.JWTSecret),
		CSRFKey:             []byte(fc.Auth.CSRFKey),
		AccessTokenTTL:      fc.Auth.AccessTokenTTL,
		RefreshTokenTTL:     fc.Auth.RefreshTokenTTL,
		SecureCookies:       fc.Server.SecureCookies,
		CompressEnabled:     fc.Server.CompressEnabled,
		MaxRequestBodyBytes: fc.Server.MaxRequestBodyBytes,
		ShutdownTimeout:     fc.Server.ShutdownTimeout,
		DevMode:             fc.Server.DevMode,
		TrustProxyHeaders:   fc.Server.TrustProxyHeaders,
		RedisURL:            fc.Redis.URL,
		RedisKeyPrefix:      fc.Redis.KeyPrefix,
		MongoURL:            fc.Mongo.URL,
		MongoDatabase:       fc.Mongo.Database,
		OTel: OTelConfig{
			Enabled:        fc.OTel.Enabled,
			ServiceName:    fc.OTel.ServiceName,
			Protocol:       fc.OTel.Protocol,
			Endpoint:       fc.OTel.Endpoint,
			ExportInterval: fc.OTel.ExportInterval,
			Insecure:       fc.OTel.Insecure,
		},
		RateLimitPublicRate:   fc.RateLimit.PublicRate,
		RateLimitPublicWindow: fc.RateLimit.PublicWindow,
		RateLimitAuthRate:     fc.RateLimit.AuthRate,
		RateLimitAuthWindow:   fc.RateLimit.AuthWindow,
		PprofEnabled:          fc.Pprof.Enabled,
		PprofUsername:         fc.Pprof.Username,
		PprofPassword:         fc.Pprof.Password,
	}

	// dev_mode and secure_cookies have computed defaults, so replace the
	// placeholders only when no flag, environment variable, or file set them.
	if !loader.IsExplicit("server.dev_mode") {
		cfg.DevMode = isLoopbackAddr(cfg.BindAddr)
	}
	if !loader.IsExplicit("server.secure_cookies") {
		cfg.SecureCookies = !cfg.DevMode
	}

	if cfg.DevMode {
		if len(cfg.JWTSecret) == 0 {
			cfg.JWTSecret = DevelopmentJWTSecret
		}
		if len(cfg.CSRFKey) == 0 {
			cfg.CSRFKey = DevelopmentCSRFKey
		}
	} else {
		if len(cfg.JWTSecret) == 0 {
			return Config{}, fmt.Errorf("FULLSTACK_AUTH_JWT_SECRET is required when FULLSTACK_SERVER_DEV_MODE is false (set it, or set FULLSTACK_SERVER_DEV_MODE=true for local development)")
		}
		if bytes.Equal(cfg.JWTSecret, DevelopmentJWTSecret) {
			return Config{}, fmt.Errorf("FULLSTACK_AUTH_JWT_SECRET must not be the development value when FULLSTACK_SERVER_DEV_MODE is false")
		}
		if len(cfg.CSRFKey) == 0 {
			return Config{}, fmt.Errorf("FULLSTACK_AUTH_CSRF_KEY is required when FULLSTACK_SERVER_DEV_MODE is false (set it, or set FULLSTACK_SERVER_DEV_MODE=true for local development)")
		}
		if bytes.Equal(cfg.CSRFKey, DevelopmentCSRFKey) {
			return Config{}, fmt.Errorf("FULLSTACK_AUTH_CSRF_KEY must not be the development value when FULLSTACK_SERVER_DEV_MODE is false")
		}
	}

	if cfg.ShutdownTimeout <= 0 {
		return Config{}, fmt.Errorf("FULLSTACK_SERVER_SHUTDOWN_TIMEOUT must be positive, got %s", cfg.ShutdownTimeout)
	}
	if cfg.MaxRequestBodyBytes <= 0 {
		return Config{}, fmt.Errorf("FULLSTACK_SERVER_MAX_REQUEST_BODY_BYTES must be positive, got %d", cfg.MaxRequestBodyBytes)
	}
	if cfg.AccessTokenTTL <= 0 {
		return Config{}, fmt.Errorf("FULLSTACK_AUTH_ACCESS_TOKEN_TTL must be positive, got %s", cfg.AccessTokenTTL)
	}
	if cfg.RefreshTokenTTL <= 0 {
		return Config{}, fmt.Errorf("FULLSTACK_AUTH_REFRESH_TOKEN_TTL must be positive, got %s", cfg.RefreshTokenTTL)
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, fmt.Errorf("FULLSTACK_AUTH_JWT_SECRET must be at least 32 bytes, got %d", len(cfg.JWTSecret))
	}
	if len(cfg.CSRFKey) < 32 {
		return Config{}, fmt.Errorf("FULLSTACK_AUTH_CSRF_KEY must be at least 32 bytes, got %d", len(cfg.CSRFKey))
	}

	return cfg, nil
}

func defaultFileConfig() fileConfig {
	return fileConfig{
		Server: serverConfig{
			BindAddr:            DefaultBindAddr,
			CompressEnabled:     true,
			MaxRequestBodyBytes: DefaultMaxRequestBodyBytes,
			ShutdownTimeout:     DefaultShutdownTimeout,
		},
		Auth: authConfig{
			AccessTokenTTL:  DefaultAccessTokenTTL,
			RefreshTokenTTL: DefaultRefreshTokenTTL,
		},
		Redis: redisConfig{KeyPrefix: DefaultRedisKeyPrefix},
		Mongo: mongoConfig{Database: DefaultMongoDatabase},
		OTel: otelConfig{
			ServiceName:    DefaultOTelService,
			Protocol:       DefaultOTelProtocol,
			Endpoint:       DefaultOTelEndpoint,
			ExportInterval: DefaultOTelExportInterval,
		},
		RateLimit: rateLimitConfig{
			PublicRate:   DefaultPublicRateLimit,
			PublicWindow: DefaultRateWindow,
			AuthRate:     DefaultAuthRateLimit,
			AuthWindow:   DefaultRateWindow,
		},
	}
}

// isLoopbackAddr reports whether addr points at a loopback interface. It
// accepts addresses with or without a port.
func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
