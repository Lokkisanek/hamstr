# 2. Use SQLite for metadata, with PostgreSQL as a later option

- **Status:** Accepted
- **Date:** 2026-12-11

## Context

Besides backup data (stored by Kopia, see [ADR 1](0001-backup-engine-kopia.md)) the server
keeps metadata: users, devices, schedules, job history, photo/asset index, plugin settings,
and later AI results. Hamstr must run on a Raspberry Pi and inside a Home Assistant add-on
with zero extra setup, yet some users will have libraries with hundreds of thousands of
photos.

## Options considered

1. **SQLite only** — embedded, zero setup, a single file to back up.
2. **PostgreSQL only** — scales well, rich features, but an extra container and more RAM,
   awkward in the HA add-on.
3. **SQLite by default, PostgreSQL optional** — best of both, at the cost of supporting two
   SQL dialects.

## Decision

**Option 3, implemented in two steps:**

- v0.1–v0.5: **SQLite only**, using the pure-Go driver `modernc.org/sqlite`. No CGO means
  simple cross-compilation for amd64/arm64 and tiny static Docker images.
  WAL mode, foreign keys on, one database file in the data directory.
- Before v1.0: add optional **PostgreSQL** support once the schema has settled. Queries go
  through a small repository layer so the second dialect stays contained.

Vector search for AI photo indexing is **not** decided here; it gets its own ADR in v0.6
(candidates: `sqlite-vec`, `pgvector`, an embedded vector index inside the AI plugin).

## Consequences

- ➕ `docker run` with one volume is all a user needs.
- ➕ The metadata DB can be backed up by Hamstr itself (online backup API).
- ➖ SQLite allows one writer at a time; fine for a household, and the reason PostgreSQL
  stays on the roadmap.
- ➖ Schema migrations must be written carefully to stay portable to PostgreSQL later.
