# Hamstr server

The Go backend: REST API, device pairing, scheduler, backup engine, metadata database,
plugin host, and it serves the web UI. See [ARCHITECTURE.md](../docs/ARCHITECTURE.md#server--server-go).

**Current state (v0.1):** configuration, logging, SQLite database with migrations, first-run
setup, accounts with sign-in sessions, and the embedded web UI.

## Run it

With Docker (from the repository root):

```bash
docker compose -f deploy/docker/compose.yaml -f deploy/docker/compose.build.yaml up -d --build
docker logs hamstr        # shows the one-time setup code
open http://localhost:4267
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
| `HAMSTR_TRUSTED_PROXIES` | `private` | Proxies whose `X-Forwarded-For` is believed: `private`, `cloudflare`, `none`, IP addresses or CIDR ranges, comma-separated. See below. |

### Behind a reverse proxy or tunnel

Hamstr limits wrong passwords and pairing codes per client address. Behind a proxy, every
request seems to come from the proxy, so Hamstr needs to know which proxies to believe when they
report the real client in `X-Forwarded-For`.

| Your setup | `HAMSTR_TRUSTED_PROXIES` |
|---|---|
| Cloudflare Tunnel, Traefik, Caddy, nginx, Nginx Proxy Manager or Coolify on your network | `private` (default) |
| Cloudflare proxy straight to a forwarded port on your router | `cloudflare` |
| Both of the above | `cloudflare,private` |
| No proxy; Hamstr is reached directly, also from outside | `none` |
| A proxy at a specific public address | that address or range, e.g. `203.0.113.10` |

The header is only read when the request comes from a trusted proxy, and from the right: the
first address that is not a trusted proxy is the client, so clients can't fake it. Hamstr marks
its session cookie `Secure` when the request arrived over HTTPS, read from `X-Forwarded-Proto`
under the same rule.

WebDAV (used by devices for backups) needs the `PROPFIND`, `PUT`, `MKCOL`, `MOVE` and `DELETE`
methods and request bodies up to about 50 MB to pass through the proxy. Cloudflare and the
common proxies allow this by default.

## Commands

```
hamstr              start the server (same as "hamstr serve")
hamstr healthcheck  exit 0 if the local server is healthy (used by Docker)
hamstr version      print the version
```

## API

All request bodies are JSON (`Content-Type: application/json` is required, which also blocks
cross-site form posts). Errors look like `{"error": {"code": "...", "message": "..."}}`.

| Method | Path | Auth | Description |
|---|---|---|---|
| `GET` | `/api/v1/health` | — | Status, version, instance ID, dependency checks. `200` healthy, `503` degraded. |
| `GET` | `/api/v1/setup/status` | — | `{"complete": bool}` |
| `POST` | `/api/v1/setup/verify-code` | setup code | Checks the one-time setup code. |
| `POST` | `/api/v1/setup/check-storage` | setup code | Validates a backup folder, returns free/total bytes. |
| `POST` | `/api/v1/setup` | setup code | Creates the admin, stores the storage path, returns the recovery key once, signs in. |
| `POST` | `/api/v1/auth/login` | — | Signs in; sets the `hamstr_session` cookie. 10 failures per IP per 15 min are allowed. |
| `POST` | `/api/v1/auth/logout` | — | Ends the session. |
| `GET` | `/api/v1/auth/me` | session | The signed-in user. |
| `GET` | `/api/v1/server` | session | Version, instance ID and storage status for the dashboard. |
| `GET` | `/api/v1/devices` | session | Paired devices that have not been removed. |
| `POST` | `/api/v1/devices/pairing-codes` | admin | Creates a one-time pairing code, valid for 10 minutes. |
| `POST` | `/api/v1/devices/pair` | pairing code | Pairs a device; creates its encrypted repository and returns its credentials once. 10 wrong codes per IP per 15 min are allowed. |
| `DELETE` | `/api/v1/devices/{id}` | admin | Revokes a device. Its backups stay on disk. |
| `GET` | `/api/v1/devices/{id}/folders` | session | The folders the device backs up, each with its newest backup. |
| `GET` | `/api/v1/devices/{id}/snapshots?folder=PATH` | session | Every kept backup of one folder, newest first. |
| `GET` | `/api/v1/devices/{id}/snapshots/{snapshot}/entries?path=a/b` | session | What a folder inside a backup holds: folders first, then files. |
| `GET` | `/api/v1/devices/{id}/snapshots/{snapshot}/file?path=a/b.jpg` | session | A file from a backup, with range requests. Images, video, audio, PDF and text are shown in the browser (text always as plain text); everything else, and any file with `&download=1`, downloads. |
| `GET` | `/api/v1/devices/{id}/snapshots/{snapshot}/zip?path=a&name=Photos` | session | A folder from a backup as a zip, built while it downloads (photos and other compressed files are stored, not recompressed). |
| `GET` | `/api/v1/search?q=words` | session | Files and folders whose name contains every word, ignoring case and accents, in the newest backup of every folder. At most 200 results, with `"more": true` if there are more. The index updates every 2 minutes.
| WebDAV | `/dav/devices/{id}/` | device token | The device's own Kopia repository folder (Basic auth: device ID + token). See [ADR 3](../docs/adr/0003-one-repository-per-device-over-webdav.md). |

### First-run security

Until an admin exists, anyone who can reach the server could claim it. To prevent that,
Hamstr prints a one-time **setup code** to its log on every start (only the person who
installed it can read the log). Every setup call needs the code; after 20 wrong codes setup
is locked until the server restarts.

## Development

```bash
go test ./...      # run tests
go vet ./...       # static checks
gofmt -w .         # format code
```

Code layout:

```
cmd/hamstr/           entry point and sub-commands
internal/auth/        Argon2id password hashing, session tokens, recovery keys
internal/config/      environment-based configuration
internal/database/    SQLite connection, embedded SQL migrations, queries
internal/httpapi/     HTTP routes and handlers
internal/setup/       one-time setup code
internal/storage/     backup folder checks and free space
internal/version/     build version, set with -ldflags
internal/webui/       embedded web UI (built from /web)
```

Add a database change by creating the next numbered file in
`internal/database/migrations/` (e.g. `0002_devices.sql`). Never edit a migration that has
already been released.
