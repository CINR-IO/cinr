# CINR

CINR is a self-hosted manager for your media stack and live TV, built with Go,
SQLite and React and licensed under AGPL-3.0.

- **Series and films:** run them in CINR, or keep Sonarr and Radarr and use them
  from CINR.
- **Your other apps:** download clients, players and tools on one dashboard.
- **Live TV:** M3U and Xtream playlists, channel editing, a TV guide, TV pairing
  and an optional [VPN](docs/VPN.md).

Every area can be switched off. A first [Samsung TV app](tv/README.md) can be
built from source; it has not been tried on a real TV yet. There are no apps for
other TVs yet.

## Status

CINR is in alpha and is not declared production-ready. [Features](FEATURES.md)
lists what works and what is missing. Try it on separate media and download
folders first.

## Install

- [NAS, using the ready-made image](docs/NAS.md): one Compose file, nothing to build.
- [Coolify](docs/COOLIFY.md): generates the passwords for you.
- [Other ways and all settings](docs/INSTALL.md): build from source, development,
  updates and troubleshooting.

## Use

- [Series and films](docs/MANAGER.md): folders, quality, indexers, downloads,
  imports, moving from Sonarr and Radarr, collections.
- [VPN for live TV](docs/VPN.md)
- [Backup and restore](docs/backup.md)

## Develop

[Development](DEVELOPMENT.md) · [Architecture](ARCHITECTURE.md) ·
[Backend and API](docs/backend.md) · [Design](DESIGN.md) ·
[Roadmap](ROADMAP.md) · [Security](SECURITY.md)
