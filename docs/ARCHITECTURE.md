# Architecture

> Status: proposal. Accepted decisions are recorded in [`docs/adr/`](adr/README.md);
> those still marked **(ADR pending)** will get a record before implementation starts.

## Overview

```
 ┌─────────────┐  ┌─────────────┐  ┌──────────────┐  ┌──────────────┐
 │ iOS app     │  │ Android app │  │ Desktop agent│  │ Home         │
 │ (Flutter)   │  │ (Flutter)   │  │ Win/Mac/Linux│  │ Assistant    │
 └──────┬──────┘  └──────┬──────┘  └──────┬───────┘  └──────┬───────┘
        │ HTTPS (tus uploads)              │ HTTPS           │ HA integration
        ▼                ▼                 ▼                 ▼
 ┌──────────────────────────────────────────────────────────────────┐
 │                         Hamstr server (Go)                       │
 │  REST API + events ─ auth & device pairing ─ scheduler ─ jobs    │
 │  backup engine (Kopia) ─ metadata DB ─ plugin host ─ web UI      │
 └───────────────┬──────────────────────────────┬───────────────────┘
                 │                              │ plugin API
                 ▼                              ▼
        ┌─────────────────┐       ┌──────────────────────────────┐
        │ Repository      │       │ Plugins (containers)         │
        │ (local disk/NAS │       │ AI indexer · S3 · Telegram … │
        │  + off-site)    │       └──────────────────────────────┘
        └─────────────────┘
```

## Components

### Server — `server/` (Go)

The heart of Hamstr. A single static binary, shipped as one multi-arch Docker image
(`linux/amd64`, `linux/arm64`) at `ghcr.io/lokkisanek/hamstr`. Default port **4267**.

- **API:** REST described with OpenAPI (clients are generated from it), plus a WebSocket
  event stream for live progress.
- **Auth:** user accounts (family members), roles (admin / member), device pairing via a
  short-lived QR code, one revocable credential per device.
- **Scheduler & jobs:** backup, verify, prune, restore and index jobs with retries and
  history.
- **Backup engine:** **Kopia** used as a Go library ([ADR 1](adr/0001-backup-engine-kopia.md)).
  Gives us deduplication, compression, client-side encryption, snapshots and many storage
  backends.
- **Metadata DB:** SQLite by default (zero setup, fine for a household); PostgreSQL optional
  for large libraries ([ADR 2](adr/0002-metadata-database-sqlite.md)). Vector search for AI
  **(ADR pending, v0.6)**.
- **Uploads from phones:** resumable uploads using the [tus](https://tus.io) protocol, so a
  dropped Wi-Fi connection never restarts a 2 GB video.
- **Web UI:** built static files served by the server itself.
- **Plugin host:** discovers, configures and supervises plugins; routes events to them.

### Web UI — `web/` (Svelte + Vite)

Dashboard of all devices and their backup health, photo timeline and AI search, file browser
across snapshots, restore wizard, settings, plugin manager. Compiled into the server binary,
so the server serves the UI itself.

### Desktop agent — `agent/` (Go)

Runs as a background service with a tray icon.

- Backs up chosen folders on a schedule or on change.
- Deduplicates and encrypts **on the client** before upload, so only new chunks travel.
- Windows: uses Volume Shadow Copy (VSS) to back up open files; full system image is a
  later milestone.
- macOS: the server can also expose an SMB share as a **Time Machine** destination.
- Distributed as `.exe`/MSI (Windows), signed `.pkg` (macOS), `.deb`/`.rpm` (Linux).

### Mobile app — `mobile/` (Flutter)

One codebase for iOS and Android.

- Automatic photo and video backup in the background.
- Backup rules: Wi-Fi only, while charging, only when at home.
- Browse and search the library, download originals.
- **Platform limits:** iOS only allows apps to back up photos/videos and files the user
  picks, and decides itself when background work runs. A full iPhone backup is a later
  server-side feature (via `libimobiledevice` over the local network).

### Home Assistant — `ha/`

- **Add-on** (`ha/addon/`): wraps the standard server image so Home Assistant OS users can
  install Hamstr from the add-on store, with the web UI available through HA Ingress.
- **Integration** (`ha/integration/`, installable through HACS):
  - Registers Hamstr as a **backup location** for Home Assistant's own backups.
  - Sensors per device: last successful backup, size, status.
  - Services/buttons: start backup, verify, pause.
  - Events for automations and notifications ("phone hasn't backed up for 3 days").

### Plugins — `plugins/`

See [PLUGINS.md](PLUGINS.md). The AI photo indexer is itself an official plugin.

## Data flow: backing up a phone photo

1. The app detects a new photo and uploads it with tus to `/api/v1/uploads`.
2. The server verifies the checksum, writes it into the repository via the backup engine and
   records metadata (device, date, EXIF, location) in the DB.
3. The server emits an `asset.created` event.
4. The AI indexer plugin receives the event, computes embeddings, faces, OCR and a caption,
   and writes the results back through the plugin API.
5. The photo is now searchable in the web and mobile apps; Home Assistant's
   "last backup" sensor updates.

## Security

- First-run protection: setup requires a one-time code printed to the server log, so nobody
  else on the network can claim a fresh server.
- Passwords hashed with Argon2id; sessions are random tokens stored only as SHA-256 hashes,
  in `HttpOnly`, `SameSite=Strict` cookies.
- TLS everywhere (built-in self-signed certificate or bring your own / reverse proxy).
- Repository encryption at rest (handled by the backup engine); the encryption password is
  never stored in plain text and **must be backed up by the user** — the setup wizard forces
  a recovery kit download.
- Plugins run in their own containers with only the permissions their manifest declares.
- Responsible disclosure process in [SECURITY.md](../SECURITY.md).

## Deployment targets — `deploy/`

One image, many wrappers: Docker Compose, Home Assistant add-on, Synology Container Manager,
TrueNAS app, Unraid template. Proxmox users run the Compose file in an LXC or VM.
