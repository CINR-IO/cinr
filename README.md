# CINR

Self-hosted, AGPL-3.0 TV and movie automation built with Go, SQLite and React.
The independent catalogue connects to TMDB, Newznab/Torznab indexers,
SABnzbd/qBittorrent and an optional Emby server.

## Install on a UGREEN NAS

Follow the [full UGREEN / Docker installation README](docs/UGREEN_INSTALL.md).
It includes `compose.nas.yaml`, `.env.nas.example`, isolated bind-mounted storage,
setup, integrations, updates and offline recovery for `/volume2/docker/cinr-dev`.

Development continues toward the functional alpha. **Alpha readiness has not been
asserted.** See [implementation status and remaining acceptance work](docs/ALPHA_IMPLEMENTATION.md).

Use the [isolated development deployment](docs/development-deployment.md) to keep
CINR separate from an existing media stack. The default Compose file mounts test
media read-only; `compose.dev.yaml` provides independent writable test volumes.
Never mount production media writable during initial development testing.

CI runs Go build/tests/race/vet, frontend tests and TypeScript compilation,
isolated filesystem/service fixtures, container authentication/persistence/restore,
responsive browser interactions and AMD64/ARM64 Docker builds.

[Architecture](ARCHITECTURE.md) · [Design](DESIGN.md) · [Security](SECURITY.md)
