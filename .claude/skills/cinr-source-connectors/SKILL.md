---
name: cinr-source-connectors
description: Use when building or reviewing how Cinr connects to a source - M3U or Xtream live TV, XMLTV guide data, Silo, Jellyfin or Emby.
---

# Cinr source connectors

Each source is its own connector behind one shared interface. Screens never call a source API directly.
Video goes from the source to the TV. Cinr stores settings and never relays streams.

## Shared interface

Every connector reports what it can do, so screens hide what is missing:

- `capabilities()` - live, guide, movies, series, search, catch-up
- `verify()` - check the address and login before saving them
- `browse()`, `guide()`, `playback(item)` - playback returns a URL, container, and any headers or token
- Errors map to one set: unreachable, unauthorised, rate_limited, unsupported

Setups: (1) Cinr live TV + Silo, (2) Cinr live TV + Jellyfin or Emby, (3) Silo only.
Cinr live TV only is suggested but not yet agreed.

## M3U

- Starts with `#EXTM3U`; the header may give a guide address (`url-tvg` or `x-tvg-url`).
- `#EXTINF` attributes: `tvg-id`, `tvg-name`, `tvg-logo`, `group-title`. All are optional in practice.
- The next non-comment line is the stream address.
- Parse line by line with a size limit. Lists can be very large; page them, never render all rows.

## Xtream (unofficial, check against the user's provider)

- `player_api.php?username=&password=` returns account details.
- Actions include `get_live_categories`, `get_live_streams`, `get_vod_streams`, `get_series`.
- Live streams: `/live/{username}/{password}/{stream_id}.{ext}`; guide: `/xmltv.php`.
- Credentials sit inside URLs, so never log a stream or playlist URL.

## XMLTV guide

- `<programme start stop channel>`; `channel` matches the playlist's `tvg-id`.
- Times look like `YYYYMMDDHHMMSS +0000`. Store UTC, show local time.
- Stream-parse large and gzipped files on the server. Send the TV only the window it shows.

## Silo

- Use `/api/v2`. Confirm the address speaks it before sending any credential.
- Code sign-in: `GET /auth/device/capability`, then `POST /auth/device/start`, `/poll` and cancel.
  Tokens are handed over once. Reference: Auger `src/session/deviceLogin.ts` and `src/api/operations.ts`.
- Wire types: Auger `src/contracts/v2/`. Copying them means keeping the AGPL notices.
- Silo's live TV plugins are community-made. Cinr supplies its own live TV.

## Jellyfin

- Quick Connect: `POST /QuickConnect/Initiate` gives a `Code` to show and a `Secret` to keep.
  Poll `GET /QuickConnect/Connect` with the secret until authenticated, then
  `POST /Users/AuthenticateWithQuickConnect`.
- The server admin can turn Quick Connect off, so keep a password fallback.
- Never ship or store an admin API key on a TV.

## Emby

- A separate connector from Jellyfin. The APIs share history but have diverged.
- Do not assume Quick Connect exists. Check Emby's current API docs before choosing sign-in.
- CINR already talks to Emby server-side with `X-Emby-Token` (`collections.go`); that key stays on the server.

## Jellyfin and Emby live TV

Both can serve their own live TV. In setup 2, Cinr live TV is the one shown.
Ask the owner before merging or offering both.

## Tests

Use made-up playlists and legal free streams as fixtures. Never commit a real provider address or login.
