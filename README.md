# zerohttp-example-fullstack

[![CI](https://github.com/zerohttp-dev/example-fullstack/actions/workflows/test.yaml/badge.svg)](https://github.com/zerohttp-dev/example-fullstack/actions/workflows/test.yaml)
[![Coverage Status](https://coveralls.io/repos/github/zerohttp-dev/example-fullstack/badge.svg?branch=master)](https://coveralls.io/github/zerohttp-dev/example-fullstack?branch=master)

A full-stack starter: a [Solid](https://solidjs.com/) single-page app served by a
[zerohttp](https://github.com/zerohttp-dev/zerohttp) Go API. The built frontend is
embedded in the Go binary, so production is one process with no separate web
server. Use it as a template: keep the wiring, replace the demo store and notes
with your domain.

## Features

- **Single binary.** `go build` embeds `web/dist`; the SPA and API share an
  origin, so cookies stay first-party.
- **Cookie sessions.** Access and refresh JWTs are `HttpOnly` and `SameSite`,
  issued and validated by `zerohttp/middleware/jwtauth`. The SPA never sees
  them.
- **CSRF protection.** `zerohttp/middleware/csrf` guards every
  cookie-authenticated mutation, including login. The client mirrors the
  rotating `X-CSRF-Token` response header. Bearer requests are exempt.
- **Silent refresh.** The client retries a 401 once after
  `POST /api/auth/refresh`; refreshes are coordinated across tabs with Web
  Locks, so tabs do not retire each other's tokens.
- **Typed API + OpenAPI 3.1.** Handlers declare request and response structs
  once; the spec is generated at `/api/openapi.json`.
- **Generated TypeScript client.** `openapi/clientgen` turns that spec into the
  SPA's client, so routes and models cannot drift from the Go handlers.
- **Secure defaults.** Fail-closed configuration, Argon2id passwords, a strict
  CSP, HSTS when cookies are secure, body limits, request IDs, panic recovery,
  and compression.
- **Rate limiting.** A public tier bounds `/api/` per client key (600/min by
  default) and a stricter tier guards credential endpoints (60/min). With
  `FULLSTACK_REDIS_URL` both are shared across instances.
- **Health checks.** Kubernetes-style `/livez`, `/readyz`, and `/startupz`
  probes. Readiness pings MongoDB and Redis when configured.
- **Observability.** Structured JSON logs with `trace_id` and `span_id`
  correlation, optional OpenTelemetry logs, HTTP RED metrics, and traces over
  OTLP, and optional Go runtime profiling at `/debug/pprof` with basic auth
  and a loopback-only IP allowlist.
- **MongoDB persistence.** With `FULLSTACK_MONGO_URL`, users and notes live in MongoDB.
  Without it, the bundled in-memory store keeps the demo zero-dependency.
- **Optional Redis.** `FULLSTACK_REDIS_URL` shares refresh-token revocation and rate
  limits across instances.
- **One-command dev loop.** Vite proxies `/api` to the Go server, so
  `npm run dev` hot-reloads against the real backend.

## Requirements

Go 1.27+, Node.js 26+, and npm 11+. MongoDB 7+ and Redis 8+ are optional
(needed for `FULLSTACK_MONGO_URL`, `FULLSTACK_REDIS_URL`, and the compose stack), as are Docker and
Compose v2.

## Quick start

```shell
make run           # installs SPA deps on first run, API on :8080
make web-dev       # SPA on :5173, proxies /api
```

Open http://localhost:5173 and sign in with `demo@example.com` / `password123`.
The demo account is seeded only in development mode.

### Production-style local run

```shell
make build
./bin/server        # http://localhost:8080
```

### Docker

```shell
make docker-build
make docker-run
```

The image builds the SPA and Go binary in separate stages, runs distroless, and
cross-compiles to the image's target platform.

It fails closed: the bundled `config.docker.toml` listens on `0.0.0.0:8080`,
which disables development mode, so `make docker-run` sets `FULLSTACK_SERVER_DEV_MODE=true` for
the demo. For a real deployment, provide `FULLSTACK_AUTH_JWT_SECRET` and `FULLSTACK_AUTH_CSRF_KEY`, and keep
`FULLSTACK_SERVER_SECURE_COOKIES=true` behind HTTPS. The compose stack adds MongoDB (a
single-member replica set), Redis, and Grafana LGTM for logs, metrics, and
traces:

```shell
make compose-up
```

Open http://localhost:3000 to view the provisioned RED metrics dashboard and
explore logs and traces. The stack requires no login and links logs and metrics
back to traces by `trace_id`. A named volume persists telemetry under `/data`;
this stack is intended for local development and demos.

## Configuration

Configuration comes from a TOML file, with environment variables and flags
overriding it. Copy [`config.example.toml`](config.example.toml) to
`config.toml`, or pass `--config path/to/config.toml` (or set `FULLSTACK_CONFIG`).
Priority is flags > env > file > defaults. Environment variables use the
`FULLSTACK_` prefix and the dotted TOML path with dots replaced by underscores,
for example `FULLSTACK_SERVER_BIND_ADDR` for `server.bind_addr`.

| Variable | TOML key | Default | Description |
|---|---|---|---|
| `FULLSTACK_SERVER_BIND_ADDR` | `server.bind_addr` | `localhost:8080` | Listen address. Use `0.0.0.0:8080` in a container. |
| `FULLSTACK_SERVER_DEV_MODE` | `server.dev_mode` | loopback `FULLSTACK_SERVER_BIND_ADDR`: `true`, else `false` | Use development secrets and seed the demo account. |
| `FULLSTACK_AUTH_JWT_SECRET` | `auth.jwt_secret` | development value in dev | HS256 signing key, 32+ bytes. Required outside dev; the dev value is rejected. |
| `FULLSTACK_AUTH_CSRF_KEY` | `auth.csrf_key` | development value in dev | CSRF HMAC key, 32+ bytes. Required outside dev; the dev value is rejected. |
| `FULLSTACK_AUTH_ACCESS_TOKEN_TTL` | `auth.access_token_ttl` | `15m` | Access token lifetime. |
| `FULLSTACK_AUTH_REFRESH_TOKEN_TTL` | `auth.refresh_token_ttl` | `168h` | Refresh token lifetime. |
| `FULLSTACK_SERVER_SECURE_COOKIES` | `server.secure_cookies` | `true` outside dev | Set the `Secure` cookie flag. Keep on behind HTTPS. |
| `FULLSTACK_SERVER_TRUST_PROXY_HEADERS` | `server.trust_proxy_headers` | `false` | Key credential limits by the first `X-Forwarded-For` address. Only behind a trusted proxy. |
| `FULLSTACK_SERVER_COMPRESS_ENABLED` | `server.compress_enabled` | `true` | Compress responses. Set `false` when a load balancer or reverse proxy already compresses. |
| `FULLSTACK_SERVER_MAX_REQUEST_BODY_BYTES` | `server.max_request_body_bytes` | `1048576` | Maximum request body size in bytes. |
| `FULLSTACK_REDIS_URL` | `redis.url` | none | Enable Redis-backed revocation and rate limiting. Startup fails if Redis is unreachable. |
| `FULLSTACK_REDIS_KEY_PREFIX` | `redis.key_prefix` | `zerohttp-example-fullstack:` | Prefix for Redis keys. |
| `FULLSTACK_MONGO_URL` | `mongo.url` | none | Use MongoDB for users and notes instead of the in-memory store. Startup fails if MongoDB is unreachable. Needs a replica set. |
| `FULLSTACK_MONGO_DATABASE` | `mongo.database` | `zerohttp-example-fullstack` | MongoDB database name. |
| `FULLSTACK_OTEL_ENABLED` | `otel.enabled` | `false` | Enable OpenTelemetry logs, metrics, and traces. |
| `FULLSTACK_OTEL_SERVICE_NAME` | `otel.service_name` | `fullstack` | OpenTelemetry service name. |
| `FULLSTACK_OTEL_PROTOCOL` | `otel.protocol` | `grpc` | OTLP transport (`grpc` or `http`). |
| `FULLSTACK_OTEL_ENDPOINT` | `otel.endpoint` | `localhost:4317` | OTLP collector address. |
| `FULLSTACK_OTEL_EXPORT_INTERVAL` | `otel.export_interval` | `5s` | Batch export interval for logs, metrics, and traces. |
| `FULLSTACK_OTEL_INSECURE` | `otel.insecure` | `false` | Disable TLS for the OTLP connection. |
| `FULLSTACK_RATE_LIMIT_PUBLIC_RATE` | `rate_limit.public_rate` | `600` | Requests per window to `/api/` per key. |
| `FULLSTACK_RATE_LIMIT_PUBLIC_WINDOW` | `rate_limit.public_window` | `1m` | Window for the public tier. |
| `FULLSTACK_RATE_LIMIT_AUTH_RATE` | `rate_limit.auth_rate` | `60` | Requests per window to credential endpoints. |
| `FULLSTACK_RATE_LIMIT_AUTH_WINDOW` | `rate_limit.auth_window` | `1m` | Window for the credential tier. |
| `FULLSTACK_PPROF_ENABLED` | `pprof.enabled` | `false` | Expose `/debug/pprof`. Requires basic auth and a loopback client by default. |
| `FULLSTACK_PPROF_USERNAME` | `pprof.username` | `pprof` | pprof basic auth username. |
| `FULLSTACK_PPROF_PASSWORD` | `pprof.password` | generated | pprof basic auth password; auto-generated when empty. |

`FULLSTACK_SERVER_DEV_MODE` is inferred from `FULLSTACK_SERVER_BIND_ADDR`: loopback addresses get the development
secrets and demo user; other addresses, including the container's `0.0.0.0`,
require real secrets. The variable and `server.dev_mode` override the inference
both ways.

Without `--config` or `FULLSTACK_CONFIG`, the server searches `.`, `/etc/fullstack/`,
and `$HOME/.config/fullstack` for `config.toml`. The Docker image
uses `config.docker.toml` at `/config.toml`.

### MongoDB-backed state

With `FULLSTACK_MONGO_URL`, users and notes are stored in MongoDB instead of the
in-memory store, so data survives restarts and is shared across instances. The
URL needs a replica set: the compose stack runs a single-member `rs0`, and the
healthcheck initiates it. `FULLSTACK_MONGO_DATABASE` selects the database
(`zerohttp-example-fullstack` by default).

The store creates its indexes at startup: unique `id` and `email` on users, and
unique `id` plus a `user_id`/`updated_at` index on notes. Note queries are
scoped to the owning user, so IDs cannot be read or changed across accounts.

### Observability

Logs are always written to stdout as JSON, with `trace_id` and `span_id` added
when a request has an active span. When `otel.enabled` is true, the app also
exports:

- logs over OTLP/gRPC or OTLP/HTTP
- standard OpenTelemetry HTTP server metrics over OTLP/gRPC or OTLP/HTTP,
  including request duration, request and response body sizes, and active
  requests
- traces over OTLP/gRPC or OTLP/HTTP
- middleware-specific metrics through the OpenTelemetry registry adapter, using
  the same OTLP pipeline

Logs, metrics, and traces share the configured export interval. When
`otel.protocol` is `http`, use collector port `4318` instead of the gRPC
default `4317`. Health and probe endpoints are excluded from the HTTP metrics
to keep labels clean.

The app does not expose a Prometheus `/metrics` endpoint. `compose.yaml` sends
all three signals to Grafana LGTM, which includes an OpenTelemetry Collector,
Prometheus, Tempo, Loki, and Grafana. The compose stack mounts a custom
dashboard provisioning file so only the bundled classic RED metrics dashboard
is loaded, hiding the image's JVM and native histogram dashboards. It shows
request rate, error rate, latency, and exemplar trace links.

The app adds `service.instance.id` (its hostname) to the OpenTelemetry resource
so Prometheus populates the `instance` label the dashboard filters on.

Profiling is off by default. With `FULLSTACK_PPROF_ENABLED=true`, `/debug/pprof` is
served with basic auth and only accepts loopback clients (pprof's own default
allowlist). Set both `FULLSTACK_PPROF_USERNAME` and `FULLSTACK_PPROF_PASSWORD` to
control the credentials; when both are empty a password is generated at startup
and the operator is told how to set one.

### Rate limiting

The public tier is keyed by the client address (or the first `X-Forwarded-For`
address when `FULLSTACK_SERVER_TRUST_PROXY_HEADERS=true`) and applies to all of `/api/`. The
credential tier stacks on top of it for login and registration. Set
`FULLSTACK_RATE_LIMIT_PUBLIC_RATE`, `FULLSTACK_RATE_LIMIT_PUBLIC_WINDOW`, `FULLSTACK_RATE_LIMIT_AUTH_RATE`,
and `FULLSTACK_RATE_LIMIT_AUTH_WINDOW` to tune them. A negative `public_rate` disables the
public tier.

### Redis-backed state

With `FULLSTACK_REDIS_URL`, refresh-token revocations are stored in Redis
(`jwt:revoke:<jti>`), and the credential-endpoint rate limiter uses the Redis
store from
[`zerohttp-dev/contrib`](https://github.com/zerohttp-dev/contrib). The compose
stack runs Redis with AOF persistence and a named `redis-data` volume, so
revocations survive container recreation. Rate-limit keys also persist, but
their short TTLs keep them harmless.

Without it, revocation resets on restart and each instance has its own buckets.
That is fine for one instance; set `FULLSTACK_REDIS_URL` before scaling horizontally.

## API

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/api/csrf` | - | Issue or fetch the CSRF token |
| `POST` | `/api/auth/register` | CSRF | Create an account and sign in |
| `POST` | `/api/auth/login` | CSRF | Sign in |
| `POST` | `/api/auth/refresh` | cookie + CSRF | Rotate the token pair |
| `POST` | `/api/auth/logout` | cookie + CSRF | Revoke the refresh token, clear cookies |
| `GET` | `/api/me` | cookie / bearer | Current user |
| `GET` | `/api/notes` | cookie / bearer | List notes (`?q=` search, `?limit=` cap) |
| `POST` | `/api/notes` | cookie+CSRF / bearer | Create a note |
| `GET` | `/api/notes/{id}` | cookie / bearer | Get a note |
| `PATCH` | `/api/notes/{id}` | cookie+CSRF / bearer | Update a note |
| `DELETE` | `/api/notes/{id}` | cookie+CSRF / bearer | Delete a note |
| `GET` | `/livez` | - | Liveness check |
| `GET` | `/readyz` | - | Readiness check (pings MongoDB and Redis) |
| `GET` | `/startupz` | - | Startup check |
| `GET` | `/api/openapi.json` | - | OpenAPI 3.1 document |

Cookie-authenticated mutations send `X-CSRF-Token` from `GET /api/csrf`; the
server rotates it in the same header. `Authorization: Bearer` requests skip
CSRF because a cross-site form cannot set that header, and the JWT is still
validated. Errors use [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457.html)
Problem Details. The OpenAPI document declares both schemes.

## TypeScript client

`cmd/genclient` builds the API and generates the typed client from its OpenAPI
document under `web/src/api`. Regenerate it after changing a handler or model:

```shell
make client
make client-check   # exits non-zero when the committed client is stale
```

The generated files are committed, so a fresh checkout builds without running
the generator. `web/src/lib/api.ts` wraps the generated `Client` and configures
the runtime's session policy: cookie credentials, CSRF rotation and retry,
refresh-on-401, and cross-tab refresh locking.

The TypeScript runtime is source-only and not published to npm. `npm ci` runs
`web/scripts/install-client-runtime.mjs`, which copies `@zerohttp/client` from
the zerohttp module pinned in `go.mod` and compiles it into `node_modules`.
Go is therefore required before installing the frontend.

## Project layout

```
.
├── cmd/api/            # main: load config, start server
├── cmd/genclient/      # regenerate web/src/api from the OpenAPI document
├── internal/
│   ├── api/            # routing and middleware wiring
│   ├── api/handlers/   # auth and note handlers, CSRF
│   ├── auth/           # password hashing, JWT token store
│   ├── config/         # TOML and environment configuration
│   ├── models/         # internal models, DTOs, and conversions
│   └── store/          # MongoDB and in-memory data stores
├── grafana/provisioning/ # Grafana dashboard provisioning for compose
└── web/                # Solid + Vite SPA
    ├── scripts/        # builds @zerohttp/client from the Go module
    ├── src/
    │   ├── api/        # generated TypeScript client
    │   ├── lib/        # session-aware wrapper and Solid context
    │   └── pages/
    └── dist/           # build output, embedded by web/embed.go
```

`web/embed.go` embeds `web/dist`. The directory contains only a committed
`.gitignore` until you build, so `go build` works on a fresh checkout. Vite
empties `dist` and the Vite config restores the placeholder, keeping the tree
clean. `make build` and `make run` build the SPA first, running `npm ci` if the
SPA dependencies are missing.

## Development

| Command | Description |
|---|---|
| `make web-install` | Reinstall SPA dependencies and the client runtime (`npm ci`); web targets do this automatically when needed |
| `make client` | Regenerate `web/src/api` from the OpenAPI document |
| `make client-check` | Verify the committed client is current |
| `make run` | Build the SPA and run the server on `:8080` |
| `make web-dev` | Vite dev server on `:5173` with HMR |
| `make build` | Typecheck and build the SPA, then the Go binary |
| `make test` | Go and frontend tests |
| `make lint` | golangci-lint and Biome |
| `make cover-html` | Go coverage report |
| `make docker-build` | Build the production image |
| `make compose-up` | Run the app, MongoDB, Redis, and Grafana LGTM |
| `make compose-down` | Stop the compose stack |

Point the dev proxy elsewhere with `API_URL=http://localhost:9000 npm run dev`.

## Production checklist

- Set unique 32+ byte `FULLSTACK_AUTH_JWT_SECRET` and `FULLSTACK_AUTH_CSRF_KEY`; leave `FULLSTACK_SERVER_DEV_MODE` off. Serve
  over HTTPS with `FULLSTACK_SERVER_SECURE_COOKIES=true`.
- HSTS turns on with secure cookies and covers only the exact host. Set
  `IncludeSubdomains: true` in `internal/api/server.go` only when every
  subdomain is HTTPS.
- Set `FULLSTACK_MONGO_URL` to persist users and notes. The handlers depend on the
  `store.DataStore` interface, so a different database only needs a new
  implementation of that interface.
- Set `FULLSTACK_REDIS_URL` before running more than one instance.
- Set `FULLSTACK_OTEL_ENDPOINT` to your collector, keep TLS enabled with
  `FULLSTACK_OTEL_INSECURE=false`, and set `FULLSTACK_OTEL_PROTOCOL=http` when
  the collector uses OTLP/HTTP on port `4318`.
- Review the rate limits; they are deliberately generous defaults, not tuned
  for your traffic.
- Leave `FULLSTACK_PPROF_ENABLED` off in production unless you need profiling; if you do,
  set explicit credentials and keep pprof's IP allowlist at loopback or your
  internal ranges.
- Enable `FULLSTACK_SERVER_TRUST_PROXY_HEADERS` only behind a proxy that overwrites
  `X-Forwarded-For`; otherwise clients can spoof the limit key.
- Set `FULLSTACK_SERVER_COMPRESS_ENABLED=false` when the ingress compresses responses, so the
  app does not compress twice.
- Treat refresh tokens as single-use. The bundled SPA serializes refreshes
  across tabs; other clients must do the same.
- Tune Argon2id in `internal/auth/password.go` (19 MiB, 2 iterations, 1 lane by
  default).
- Update the CSP in `internal/api` if you add inline scripts or third-party
  origins.

## License

MIT License - see [LICENSE](LICENSE) for details.
