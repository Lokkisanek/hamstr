# Hamstr server

The Go backend: REST API, device pairing, scheduler, backup engine, metadata database,
plugin host, and it serves the web UI. See [ARCHITECTURE.md](../docs/ARCHITECTURE.md#server--server-go).

**Current state (v0.1 in progress):** configuration, logging, SQLite database with
migrations, and a health endpoint.

## Run it

With Docker (from the repository root):

```bash
docker compose -f deploy/docker/compose.yaml up -d --build
curl http://localhost:4267/api/v1/health
```

With Go 1.26+ (from this folder):

```bash
go run ./cmd/hamstr
```

## Configuration

All settings are environment variables:

| Variable | Default | Meaning |
|---|---|---|
| `HAMSTR_LISTEN_ADDR` | `:4267` | Address and port to listen on (4267 = "HAMS" on a phone keypad) |
| `HAMSTR_DATA_DIR` | `./data` (`/data` in Docker) | Where the database and server state live |
| `HAMSTR_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `HAMSTR_LOG_FORMAT` | `text` | `text` or `json` |

## Commands

```
hamstr              start the server (same as "hamstr serve")
hamstr healthcheck  exit 0 if the local server is healthy (used by Docker)
hamstr version      print the version
```

## API

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/health` | Server status, version, instance ID and dependency checks. `200` when healthy, `503` when degraded. |

## Development

```bash
go test ./...      # run tests
go vet ./...       # static checks
gofmt -w .         # format code
```

Code layout:

```
cmd/hamstr/           entry point and sub-commands
internal/config/      environment-based configuration
internal/database/    SQLite connection and embedded SQL migrations
internal/httpapi/     HTTP routes and handlers
internal/version/     build version, set with -ldflags
```

Add a database change by creating the next numbered file in
`internal/database/migrations/` (e.g. `0002_devices.sql`). Never edit a migration that has
already been released.
