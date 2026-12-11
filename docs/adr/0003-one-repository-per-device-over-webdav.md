# 3. One Kopia repository per device, reached over WebDAV

- **Status:** Accepted
- **Date:** 2026-12-11
- **Amends:** [ADR 1](0001-backup-engine-kopia.md) (how devices reach the backup engine)

## Context

ADR 1 chose Kopia and assumed the server would run Kopia's *repository server* so desktop
agents deduplicate and encrypt locally. While building v0.2 we found that Kopia's server lives
in `internal/server` and cannot be imported as a library. Running the separate `kopia` binary
as a sidecar would mean managing a second process, its users and its TLS inside every Hamstr
install (Docker, Home Assistant add-on, NAS packages).

Everything a client needs *is* public: `repo`, `repo/blob/webdav`, `repo/blob/filesystem`,
`snapshot/upload`, `snapshot/restore`. A spike confirmed the full cycle: the server
initializes a repository, an agent backs up a folder through a WebDAV endpoint, and the server
opens the same repository locally to list and restore snapshots.

## Decision

1. **One repository per device** at `<storage>/devices/<device-id>/repo`. A small,
   non-secret `device.json` next to it records the device ID and name.
2. **Per-device password derived from the recovery key:**
   `HKDF-SHA256(recovery key, info = "hamstr/device-repository/v1/<device-id>")`, 32 bytes,
   base64url. The recovery key from the setup wizard plus the storage folder are enough to
   open every device's backups, even if the server and its database are gone.
3. **Transport:** the Hamstr server serves each device's repository folder over WebDAV at
   `/dav/devices/<device-id>/`, authenticated with HTTP Basic auth (user = device ID,
   password = a random device token stored only as a SHA-256 hash). A device can reach only
   its own folder.
4. **Pairing:** an admin creates a one-time pairing code in the web UI (10 minutes, single
   use, stored hashed). The agent exchanges it for its device ID, token and repository
   password, then deduplicates, compresses and encrypts locally with the Kopia library.

## Consequences

- ➕ No sidecar process; everything stays inside one Go binary on the server and the agent.
- ➕ Data is encrypted on the device before it leaves it. A stolen or compromised device
  exposes only its own backups, not the whole household's.
- ➕ The recovery kit is a real disaster-recovery tool (document a `hamstr recover` command).
- ➖ No deduplication *across* devices. Acceptable: devices rarely share large files, and
  phones will upload through a different path anyway.
- ➖ A compromised device could delete its own backups through WebDAV. Planned mitigation:
  an append-only mode that refuses deletes except during server-run maintenance.
- ➖ Over plain HTTP the device token is visible on the network (the data itself is already
  encrypted). Built-in TLS is on the roadmap; until then, use a reverse proxy with HTTPS
  outside the home network.
