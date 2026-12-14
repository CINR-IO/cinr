# CINR

CINR puts your own IPTV playlists on your TV. Add a playlist from your phone or
computer, tidy the channels, and link the TV by scanning a code. You host it
yourself, it is open source (AGPL-3.0) and nothing is behind a payment.

CINR provides no channels. You bring a playlist you are allowed to watch.

- **Playlists:** M3U and Xtream, with FHD, HD and SD merged into one channel.
- **Channels:** rename, number, hide, merge and split, with a TV guide.
- **Films and series:** what your playlist holds, with resume on the TV.
- **TVs:** link by QR code or short code. A first
  [Samsung app](tv/README.md) is built from source and has not been tried on a
  real TV yet.
- **VPN:** send a playlist and its streams through [your own VPN](docs/VPN.md),
  so the TV needs nothing installed.

CINR is in alpha. [Features](FEATURES.md) lists what works and what is missing.

## Install

- [NAS, using the ready-made image](docs/NAS.md): one Compose file, nothing to build.
- [Coolify](docs/COOLIFY.md): generates the password and key for you.
- [From source, all settings and updates](docs/INSTALL.md).

[Backup and restore](docs/backup.md)

## Coming from the media manager

CINR used to manage series, films and downloads too. That version is kept at
[commit 7b82ea4](https://github.com/CINR-IO/cinr/tree/7b82ea458bf813321184db8670279a90fb8ce3a9); this one is an IPTV player. See
[updating](docs/INSTALL.md#update) before moving an existing install.

## Develop

[Development](DEVELOPMENT.md) · [Architecture](ARCHITECTURE.md) ·
[Backend and API](docs/backend.md) · [Design](DESIGN.md) ·
[Roadmap](ROADMAP.md) · [Security](SECURITY.md)
