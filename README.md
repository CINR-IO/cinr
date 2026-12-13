# CINR

CINR is self-hosted TV and movie automation built with Go, SQLite and React,
licensed under AGPL-3.0. Its independent catalogue connects to TMDB,
Newznab/Torznab indexers, SABnzbd, qBittorrent and an optional Emby server.

## Project status

CINR is under alpha development and is not yet declared production-ready.
See [implementation status](docs/ALPHA_IMPLEMENTATION.md) for supported workflows
and remaining limitations. Use isolated media and download directories during evaluation.

## Installation

- [NAS with the ready-made image](docs/NAS.md): one Compose file, nothing to build.
- [Coolify quick test](docs/COOLIFY.md): one-file deployment with generated passwords.
- [Docker installation](docs/INSTALL.md): prerequisites, deployment options and first startup.
- [UGREEN NAS installation](docs/UGREEN_INSTALL.md): UGOS Pro, persistent folders,
  permissions, configuration, integrations, updates and recovery.
- [Isolated development deployment](docs/development-deployment.md): disposable test storage.
- [Backup and restore](docs/backup.md): database snapshots and offline recovery.
- [VPN for live TV](docs/VPN.md): send playlists and streams through your own WireGuard VPN.

Examples use placeholder hostnames and configurable storage locations. Replace
placeholders with values appropriate to the deployment. Container paths such as
`/config`, `/data` and `/downloads` refer to paths inside CINR.

## Development and verification

[Development instructions](DEVELOPMENT.md) cover the Go and frontend toolchains.
[GitHub Actions](https://github.com/CINR-IO/cinr/actions) verifies builds, race tests,
static analysis, dependency locks, filesystem/service fixtures, container recovery,
responsive browser interactions and AMD64/ARM64 Docker builds.

[Architecture](ARCHITECTURE.md) · [Design](DESIGN.md) · [Features](FEATURES.md) ·
[Roadmap](ROADMAP.md) · [Security](SECURITY.md)

## Backend

Modules, connected apps, live TV playlists and TV pairing are described in
[the backend guide](docs/backend.md). The new areas have an API but no screens yet.
