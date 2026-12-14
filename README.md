# NyaSub

A lightweight private subscription management hub.

Repository: <https://github.com/nayaccr/nyasub>

NyaSub manages subscription resources, rule templates, converter profiles, access control and external service orchestration. It does not provide a forwarding service for user network traffic. Administrator diagnostics use isolated Mihomo processes to measure selected nodes through temporary proxy connections. Final Clash Meta, sing-box, Surge and other configurations are produced by a configured external Provider.

Node diagnostics support single or multiple selections, ICMP Ping, TCPing, HTTP latency through each proxy, custom download URLs, progress and cancellation. Install the optional verified core with `node scripts/install-probe-core.mjs` (Node.js 22+) and restart NyaSub to enable proxy measurements. See the [node diagnostics guide](docs/node-probes.md) for setup and limits.

## Components

- Go API, worker queue and scheduler
- Relational database contract for PostgreSQL, MySQL and SQLite; Redis is optional for cache, rate limiting and coordination
- AES-256-GCM encryption for source URLs, provider keys, subscription tokens, nodes and conversion cache blobs
- Native parsing and normalization for SS, VMess, VLESS, Trojan, Hysteria2 and TUIC
- Provider adapters for NyaSubConverter-compatible HTTP APIs, SubConverter and custom HTTP services
- Optional Shlink integration
- Static Next.js dashboard derived from FrontTemplate

NyaSubConverter remains a separate project. This repository only contains its outbound API adapter.

## Requirements

- Go 1.23 or newer
- Node.js 20 or newer
- PostgreSQL 14 or newer with `pgcrypto` and `citext` for the bundled adapter; MySQL/SQLite adapter builds use their native drivers
- Nginx is recommended for TLS termination

Docker is not required.

On first start, when the configuration is incomplete, open `/setup` to select the database, optionally configure Redis, create the first administrator and initialize the schema. The admin panel exposes `/admin/settings`; scheduler, cache TTL, public URL and Redis settings hot reload, while database credentials, bind address and encryption/session keys require a restart.

## Development

Create a PostgreSQL database, then set the required environment variables:

```powershell
$env:NYASUB_DATABASE_URL = "postgres://nyasub:password@127.0.0.1:5432/nyasub?sslmode=disable"
$env:NYASUB_MASTER_KEY = "<32 random bytes encoded as base64url>"
$env:NYASUB_COOKIE_KEY = "<independent random secret>"
```

Build the frontend and initialize the database:

```powershell
cd web
npm install
npm run build
cd ..
go run ./cmd/nyasub migrate --config config.example.yaml
go run ./cmd/nyasub admin create --username admin --password "a-long-random-password"
go run ./cmd/nyasub serve --config config.example.yaml
```

Open `http://127.0.0.1:8080`. For frontend hot reload, run `npm run dev` under `web` with `NYA_API_BACKEND=http://127.0.0.1:8080`.

## Production

1. Build `web/out` with `npm ci && npm run build`.
2. Build the Go binary with `go build -trimpath -o nyasub ./cmd/nyasub`.
3. Copy the binary, `web/out`, `migrations` and configuration to `/opt/nyasub`.
4. Install the example systemd unit and Nginx virtual host from `deploy/`.
5. Set `NYASUB_SECURE_COOKIES=true` behind HTTPS.

Environment variables override YAML settings. Secrets should only be provided through the environment. The application runs migrations before service startup when using the supplied systemd unit.

## Security model

- Source URLs are write-only after creation and never returned by user or admin APIs.
- Provider and Shlink API keys are write-only and encrypted at rest.
- Subscription tokens are bound to exactly one user/Profile pair and can be rotated independently.
- Converter responses are stored as encrypted blobs with non-secret JSON metadata.
- Pull-style converters receive short-lived bridge tickets instead of real source URLs.
- Source synchronization rejects private, loopback, link-local and reserved network destinations.
- Mutating browser requests require an HttpOnly session cookie, matching CSRF cookie/header and same-origin validation.
- Refresh requests are queued; members are limited to three per rolling 24 hours with a ten-minute interval.

## Verification

```bash
go test ./cmd/... ./internal/...
cd web && npm run typecheck && npm run build
```

Database migration integration tests require a real PostgreSQL instance. The API contract is documented in `api/openapi.yaml`.
