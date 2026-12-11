# 1. Use Kopia as the backup engine

- **Status:** Accepted, amended by [ADR 3](0003-one-repository-per-device-over-webdav.md) (devices reach repositories over WebDAV, not Kopia's repository server)
- **Date:** 2026-12-11

## Context

Hamstr must deduplicate, compress and encrypt backups, verify their integrity, and support
many storage backends. Writing that ourselves would take years and risk people's data
(see [VISION.md](../VISION.md), principle 2). We need a proven open-source engine that the
Go server and the Go desktop agent can use.

## Options considered

| | Kopia | restic | Own engine |
|---|---|---|---|
| Language | Go | Go | Go |
| License | Apache-2.0 (AGPL-compatible) | BSD-2-Clause (AGPL-compatible) | — |
| Usable as a library | ✅ public `repo` packages | ❌ core lives in `internal/`, CLI only | ✅ |
| Server for remote clients | ✅ built-in repository server; clients deduplicate and encrypt locally | ⚠️ separate `rest-server`, plain storage only | build it |
| Dedup, compression, encryption | ✅ | ✅ | build it |
| Storage backends | Filesystem, SFTP, S3, B2, Azure, GCS, WebDAV, rclone | Similar | build it |
| Maturity | Widely used, actively maintained | Widely used, very conservative | none |

## Decision

Use **Kopia** (currently v0.23.x), imported as a Go library by the server and the agent.

- The server owns the repository and runs Kopia's repository server functionality, so
  desktop agents deduplicate and encrypt on the client and upload only new content.
- Phone uploads arrive as whole files (tus) and the server writes them into the repository.
- Hamstr wraps Kopia behind its own `engine` interface inside the server, so the rest of the
  code never imports Kopia directly.

## Consequences

- ➕ We get a battle-tested storage format and many backends for free.
- ➕ One language (Go) across server, agent and engine.
- ➖ Kopia's Go API is not formally stable; upgrades may need code changes. The `engine`
  interface keeps that work in one place, and we pin exact versions.
- ➖ Kopia's repository format becomes Hamstr's format. Users can still open their data with
  the stock `kopia` CLI, which is also a disaster-recovery bonus — document this.
- If Kopia ever stops being maintained, the `engine` interface allows a migration to
  another engine (e.g. rustic/restic via CLI) without touching the rest of Hamstr.
