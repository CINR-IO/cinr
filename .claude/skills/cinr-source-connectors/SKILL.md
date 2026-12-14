---
name: cinr-source-connectors
description: Use when building or reviewing how CINR reads M3U or Xtream playlists and XMLTV guides, or the Silo plugin that shows CINR channels.
---

# CINR sources

Without a VPN, video goes from the provider to the TV. CINR stores settings and does not relay
streams. With a VPN playlist, streams pass through `internal/relay`.

## M3U

- Starts with `#EXTM3U`; the header may give a guide address (`url-tvg` or `x-tvg-url`).
- `#EXTINF` attributes: `tvg-id`, `tvg-name`, `tvg-logo`, `group-title`. All are optional in practice.
- The next non-comment line is the stream address.
- Parse line by line with a size limit. Lists can be very large; page them, never render all rows.
- Films and episodes (`/movie/`, `/series/`, video file endings) are skipped today.

## Xtream (unofficial, check against the user's provider)

- `player_api.php?username=&password=` returns account details.
- Actions include `get_live_categories`, `get_live_streams`, `get_vod_streams`, `get_series`.
- Live streams: `/live/{username}/{password}/{stream_id}.{ext}`; guide: `/xmltv.php`.
- Credentials sit inside URLs, so never log a stream or playlist URL.

## XMLTV guide

- `<programme start stop channel>`; `channel` matches the playlist's `tvg-id`.
- Times look like `YYYYMMDDHHMMSS +0000`. Store UTC, show local time.
- Stream-parse large and gzipped files on the server. Send the TV only the window it shows.

## Silo plugin

- The plugin is a client of CINR's TV API (`docs/backend.md`): pair with a code, then read config,
  channels and the guide. It never gets the provider login.
- Silo's plugin contracts are in `Silo-Server/silo-plugin-sdk`; a page inside Silo's web app uses
  `http_routes.v1`.
- Silo rules out live TV, plugins included (`docs/non-goals.md` in `silo-server`). The plugin is
  unofficial and cannot appear in Silo's own TV apps.

## Tests

Use made-up playlists and legal free streams as fixtures. Never commit a real provider address or login.
