# servekit

A collection of reusable Go components for building HTTP and gRPC APIs. Designed to reduce boilerplate and provide consistent patterns across services.

**Warning:** Pre-v1.0.0 - expect breaking changes.

[![Go Reference](https://pkg.go.dev/badge/github.com/marsolab/servekit.svg)](https://pkg.go.dev/github.com/marsolab/servekit)

## Install

```bash
go get github.com/marsolab/servekit
```

Requires **Go 1.27+**.

## Quick Start

```go
package main

import (
    "github.com/marsolab/servekit"
    "github.com/marsolab/servekit/httpkit"
    "github.com/marsolab/servekit/logkit"
)

func main() {
    logger := logkit.New(logkit.WithJSON())

    // Create a server that manages multiple listeners.
    srv := servekit.NewServer(logger)

    // Create an HTTP listener with built-in health checks and metrics.
    http := httpkit.NewListenerHTTP(":8080",
        httpkit.WithLogger(logger),
        httpkit.WithHealthCheck(),
        httpkit.WithMetrics(),
    )

    srv.RegisterListener("http", http)

    // Serve blocks until all listeners stop or the context is canceled.
    if err := srv.Serve(context.Background()); err != nil {
        logger.Error("server failed", slog.String("error", err.Error()))
        os.Exit(1)
    }
}
```

## Architecture

The foundation is a **Listener-based architecture**:

- **Server** orchestrates multiple listeners, runs them concurrently via `errgroup`, and handles graceful shutdown.
- **Listener** is any component implementing `Serve(ctx context.Context) error`.
- Built-in listeners: `httpkit.ListenerHTTP` and `grpckit.ListenerGRPC`.
- Graceful shutdown propagates through context cancellation with configurable timeouts.

Configuration throughout the codebase uses the **functional options pattern**:

```go
listener := httpkit.NewListenerHTTP(":8080",
    httpkit.WithLogger(logger),
    httpkit.WithHealthCheck(),
    httpkit.WithMetrics(),
    httpkit.WithCORS(corsOpts),
)
```

## Packages

### Core

| Package | Description |
|---------|-------------|
| `servekit` (root) | Server orchestrator - manages and runs multiple listeners concurrently |
| [`httpkit`](httpkit/) | HTTP server built on [chi](https://github.com/go-chi/chi) with routing, middleware (logging, metrics, recovery, CORS), and standardized response helpers |
| [`httpkit/statuspage`](httpkit/statuspage/) | HTML status page template for health check endpoints |
| [`grpckit`](grpckit/) | gRPC server with interceptor chains, graceful shutdown, and response utilities |

### Database

| Package | Description |
|---------|-------------|
| [`dbkit/pgkit`](dbkit/pgkit/) | PostgreSQL via [pgx/v5](https://github.com/jackc/pgx/v5) with connection pooling and health checks |
| [`dbkit/pgkit/pgmigrate`](dbkit/pgkit/pgmigrate/) | PostgreSQL migrations using [tern](https://github.com/jackc/tern/v2) |
| [`dbkit/litekit`](dbkit/litekit/) | SQLite with [Litestream](https://github.com/benbjohnson/litestream) backup support (S3 or file-based) and schema evolution |
| [`dbkit/chkit`](dbkit/chkit/) | ClickHouse client via [clickhouse-go](https://github.com/ClickHouse/clickhouse-go) |
| [`dbkit/mongokit`](dbkit/mongokit/) | MongoDB connections |
| [`dbkit/rediskit`](dbkit/rediskit/) | Redis client wrapper via [go-redis](https://github.com/redis/go-redis/v9) |

All database packages implement the `hc.HealthChecker` interface for health checks.

### Authentication

| Package | Description |
|---------|-------------|
| [`authkit/jwtkit`](authkit/jwtkit/) | JWT token signing, verification, and claims validation using [cristalhq/jwt](https://github.com/cristalhq/jwt/v5) |
| [`authkit/hashkit`](authkit/hashkit/) | Password hashing utilities |
| [`authkit/oauthkit`](authkit/oauthkit/) | HTTP authentication with Kinde or Clerk |

Register the provider flag during application startup. Clerk is the default and verifies
session tokens from the Authorization header. Pass `-oauth-provider=kinde` to use Kinde. The example reads credentials from the application's environment.

```go
cfg := oauthkit.Config{
    Kinde: oauthkit.KindeConfig{
        Domain:       os.Getenv("KINDE_DOMAIN"),
        ClientID:     os.Getenv("KINDE_CLIENT_ID"),
        ClientSecret: os.Getenv("KINDE_CLIENT_SECRET"),
        Options:      []kinde.Option{kinde.WithAudience(os.Getenv("KINDE_AUDIENCE"))},
    },
    Clerk: clerk.Config{
        SecretKey:         os.Getenv("CLERK_SECRET_KEY"),
        AuthorizedParties: []string{"https://app.example.com"},
    },
}
cfg.RegisterFlags(flag.CommandLine)
flag.Parse()

provider, err := oauthkit.NewProvider(cfg)
if err != nil {
    return err
}
router.With(provider.AuthMiddleware()).Get("/me", func(w http.ResponseWriter, r *http.Request) {
    httpkit.JSON(w, r, map[string]string{"userID": provider.Subject(r.Context())})
})
```

For Clerk user management, construct an `oauthkit/clerk` client with
`clerk.NewClient(cfg.Clerk)`. Its `Users` field exposes the user operations
from the [Clerk Go SDK quickstart](https://clerk.com/docs/go/getting-started/quickstart).

### Error Handling

| Package | Description |
|---------|-------------|
| [`errkit`](errkit/) | Sentinel errors (`ErrNotFound`, `ErrAlreadyExists`, `ErrUnauthenticated`, etc.) with automatic HTTP status code mapping |
| [`errkit/sentrykit`](errkit/sentrykit/) | Sentry integration for error reporting |

### Utilities

| Package | Description |
|---------|-------------|
| [`logkit`](logkit/) | Structured logging wrapper around `log/slog` with colored terminal output via [tint](https://github.com/lmittmann/tint) |
| [`ctxkit`](ctxkit/) | Context management utilities including error logging hooks |
| [`idkit`](idkit/) | ULID generation using [oklog/ulid](https://github.com/oklog/ulid/v2) and XID via [rs/xid](https://github.com/rs/xid) |
| [`retry`](retry/) | Retry mechanisms with configurable backoff strategies |
| [`mailkit`](mailkit/) | Email sending via [Resend](https://github.com/resend/resend-go/v2) API |
| [`slackkit`](slackkit/) | Slack notifications |
| [`tgkit`](tgkit/) | Telegram bots, channel administration, Mini App authentication, invoices, and subscriptions |
| [`tern`](tern/) | Ternary operator helper |

## HTTP Middleware

`httpkit` provides composable middleware following chi's `func(http.Handler) http.Handler` pattern:

- **LoggingMiddleware** - structured request/response logging
- **MetricsMiddleware** - Prometheus metrics collection via [VictoriaMetrics](https://github.com/VictoriaMetrics/metrics)
- **RecoveryMiddleware** - panic recovery with error reporting
- **CORSMiddleware** - CORS configuration via [go-chi/cors](https://github.com/go-chi/cors)

## Response Helpers

Standardized response functions for both HTTP and gRPC:

```go
// HTTP responses.
httpkit.JSON(w, r, data)
httpkit.HTML(w, r, htmlBytes)
httpkit.TEXT(w, r, []byte("ok"))
httpkit.ErrorHTTP(w, r, err) // maps errkit errors to HTTP status codes automatically

// gRPC responses.
grpckit.Error(err) // maps errkit errors to gRPC status codes
```

### JSON v2 compatibility

Servekit uses [Go JSON v2](https://go.dev/blog/jsonv2). `httpkit.JSON` keeps deterministic map ordering, HTML escaping, and a trailing newline. Nil slices and maps generally encode as `[]` and `{}`. Use `omitzero` to omit false or zero fields and specify a format for `time.Duration` fields, such as `json:"timeout,format:units"`.

Servekit's JSON decoders match field names case-sensitively and reject duplicate names, invalid UTF-8, and trailing JSON values.

## Health Checks

Components implement the [`hc.HealthChecker`](https://github.com/heartwilltell/hc) interface. The HTTP listener can expose a health endpoint aggregating checks from all registered services:

```go
listener := httpkit.NewListenerHTTP(":8080",
    httpkit.WithHealthCheck(pgConn, redisConn, mongoConn),
)
// GET /health returns aggregated health status.
```

## Development

Install [mise](https://mise.jdx.dev/) to manage Go, golangci-lint, and [GoHawk](https://github.com/kojah/gohawk). Go installs [Uber’s goleak](https://pkg.go.dev/go.uber.org/goleak) as a test dependency. Run these commands from the repository root.

```bash
mise trust
mise install
mise run build
mise run test       # Coverage, as on main.
mise run test:race  # Coverage and race detection, as on pull requests.
mise run lint
mise run gohawk     # Check concurrency and resource lifetimes.
mise run goleak     # Run uncached tests and check for leaked goroutines.
```

`mise run goleak` uses a temporary Go test overlay to add `goleak.VerifyTestMain` to each package with tests. New packages are discovered automatically. If a package defines its own `TestMain`, integrate the leak check there and exclude that package from the overlay in [internal/cmd/goleak/main.go](internal/cmd/goleak/main.go).

Use `mise run lint:fix` to apply automatic fixes. To run a single test, use the project's Go toolchain directly.

```bash
mise exec -- go test -run TestServer_GracefulShutdown .
```

The project uses [`go-testdeep`](https://github.com/maxatome/go-testdeep) for assertions and table-driven tests throughout.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## License

[MIT](LICENSE.md)
