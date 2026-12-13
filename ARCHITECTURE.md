# Architecture

CINR is a modular monolith: a Go backend, a React, TypeScript and Vite web app
embedded in the server, a REST API and SQLite in WAL mode. Images are built for
Linux AMD64 and ARM64.

## Parts

- Core services handle accounts, roles, settings, jobs and the activity log.
- The built-in manager owns titles, metadata, monitoring, releases and imports.
- Modules can be switched off. Connectors under `internal/apps` talk to other
  software, and the manager and dashboard share the download clients.
- Live TV, TV pairing, the stream relay and the VPN are separate packages under
  `internal/`.
- A media server is never the source of truth for the catalogue.

[The backend guide](docs/backend.md) lists each package and the API.
[Module rules](docs/modular-media-architecture.md) say how new areas are added.

## Storage and execution

Data persists under `/config`. Library folders sit under `/data` and import
sources under `/downloads`; host locations depend on the install. Background
workers reconcile downloads, refresh metadata and playlists and run scheduled
searches. Queue and import records survive restarts.

A lock on the config folder stops two CINR processes using one database,
including during restore. Containers run without privileged mode. Imports keep
the source and refuse to replace a file they should not.
