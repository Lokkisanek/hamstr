# Architecture decision records

Each significant technical decision gets a short record here: context, options considered,
decision and consequences. File names: `NNNN-short-title.md`. Accepted records are not
rewritten; a new record supersedes an old one.

| # | Decision | Status |
|---|---|---|
| [0001](0001-backup-engine-kopia.md) | Use Kopia as the backup engine | Accepted |
| [0002](0002-metadata-database-sqlite.md) | SQLite for metadata, PostgreSQL as a later option | Accepted |

Pending decisions:

- API style: REST + OpenAPI vs gRPC
- Mobile framework: Flutter vs native
- Vector search for AI indexing (v0.6)
