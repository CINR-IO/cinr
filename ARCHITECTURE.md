# Architecture

CINR is a modular monolith with a Go backend, React/TypeScript/Vite frontend,
a REST API and persistent SQLite storage using WAL mode. The frontend build is
embedded in the server. Docker builds target Linux AMD64 and ARM64.

## Module boundaries

- Core services handle authentication, roles, persistence, jobs, settings and audit history.
- Catalogue services own titles, metadata, monitoring and media-file associations.
- Acquisition services evaluate releases and coordinate indexers, clients and imports.
- Modules can be switched off, and connectors under `internal/apps` talk to other
  software. See [the backend guide](docs/backend.md).
- `internal/quality`, `internal/indexer` and `internal/mediafs` separate protocol,
  policy and filesystem operations.
- Emby is an optional integration. It is not the source of truth for the catalogue.
- Download clients are connectors, shared by the manager and the dashboard.

## Storage and execution

Configuration persists under `/config`; configured library roots reside under
`/data`, and import sources are constrained to `/downloads` in the example deployment.
Host mount locations are deployment-specific. Background workers reconcile downloads,
refresh metadata and evaluate scheduled searches. Durable queue and import-journal
records support restart recovery.

A configuration-directory lock prevents multiple CINR processes from using the same
database concurrently, including during restore. Container examples run without
privileged mode. Imports preserve source media and refuse unintended replacement.

See [implementation status](docs/ALPHA_IMPLEMENTATION.md) for limitations and
[modular media architecture](docs/modular-media-architecture.md) for extension goals.
