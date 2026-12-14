# Architecture

One Go server with a React, TypeScript and Vite web app embedded in it, a REST
API and SQLite in WAL mode. Images are built for Linux AMD64 and ARM64. The TV
app in `tv/` is separate and talks to the server over the TV API.

## Parts

- `internal/auth`: accounts, roles, sessions and app tokens.
- `internal/livetv` and `internal/channels`: playlists, channels, the guide, and
  films, series and watching progress.
- `internal/pairing`: the code flow and what a paired TV may read.
- `internal/vpn` and `internal/relay`: WireGuard tunnels, and passing VPN streams
  on to a TV.
- `internal/secrets`, `internal/outbound` and `internal/web`: shared helpers.
- The root package starts the server and wires these together.

[The backend guide](docs/backend.md) lists the API. New areas go in their own
package under `internal/` and do not reach into each other's tables.

## Storage

Everything persists under `/config`: the database, backups and the secret key.
CINR mounts no media folders. A background worker refreshes playlists. A lock on
the config folder stops two processes using one database, including during
restore.

Without a VPN, video goes from the provider to the TV and never passes through
CINR. With one, it passes through CINR so that the provider sees the VPN.
