# Backend

How CINR's server is put together, and the API the web app and TV apps build on.

## Layout

| Package | What it owns |
| --- | --- |
| `internal/modules` | The switches: each area is `off`, `connected` or `builtin` |
| `internal/auth` | Accounts, roles, web sessions, app tokens, sign-in limits |
| `internal/connections` | Saved apps, encrypted credentials, the app and dashboard API |
| `internal/apps` | The connector contract; one sub-package per family of apps |
| `internal/livetv` | Playlists (M3U and Xtream), channels, guide |
| `internal/channels` | Merging FHD, HD and SD streams into one channel |
| `internal/pairing` | TV pairing, paired TVs, media servers and the TV API |
| `internal/vpn` | WireGuard locations and the tunnels used for live TV |
| `internal/relay` | Passes VPN playlist streams through CINR to a TV |
| `internal/secrets` | Encryption of stored secrets |
| `internal/indexer`, `internal/quality`, `internal/mediafs` | Newznab/Torznab, quality rules and file imports |
| `internal/outbound` | Requests to addresses that users type in |
| `internal/web` | Small HTTP helpers |
| root package | Built-in series and film manager, and startup (`app.go`) |

The built-in series and film manager predates this layout and still lives in the
root package. The module switches hide it; it has not been split up yet.

## Modules

| Module | Modes | Default | Apps |
| --- | --- | --- | --- |
| `series` | off, connected, builtin | builtin | Sonarr |
| `movies` | off, connected, builtin | builtin | Radarr |
| `comics` | off, connected | off | Kapowarr, Mylar3 |
| `audiobooks` | off, connected | off | Chaptarr, Audiobookshelf |
| `downloads` | off, connected | connected | SABnzbd, NZBGet, qBittorrent, Transmission, Deluge, Prowlarr |
| `management` | off, connected | off | Tdarr, Cleanuparr, Reclaimerr |
| `players` | off, connected | connected | Silo, Jellyfin, Emby |
| `livetv` | off, builtin | builtin | |
| `vpn` | off, builtin | off | See [VPN](VPN.md) |

To add an app, implement `apps.App` and whichever capability interfaces it
supports, and add it to its package's `Kinds()`. No route changes are needed.

Connectors are tested against fake servers written from each project's API. They
have not all been run against live installs. No connector deletes library files,
and Reclaimerr's deletion task is never offered. Only the built-in manager's
Files page deletes a file, when an administrator asks it to.

## Accounts

The first visitor creates the `admin` account, unless `CINR_PASSWORD` already did.

| Role | Can |
| --- | --- |
| `admin` | Everything, and act for another account with `?owner=name` on playlist, TV and media server routes |
| `viewer` | Read the library; manage their own playlists, TVs and media servers |
| `customer` | Manage their own playlists, TVs and media servers only |

Accounts are created by an administrator. There is no open sign-up.

The web app signs in at `POST /login` and gets a cookie; every change must also
send an `X-CINR-Action` header. Other apps call `POST /api/auth/token` with
`{username, password, label}` and send `Authorization: Bearer <token>`.

## API

All routes need a signed-in account unless marked public.

### Accounts and modules

- `GET /api/me`, `POST /api/logout`
- `POST /api/auth/token` (public), `GET /api/tokens`, `DELETE /api/tokens/{id}`
- `GET|POST /api/users`, `DELETE /api/users/{name}` (admin)
- `GET /api/modules`, `PUT /api/modules/{id}` with `{mode}` (admin to change)

### Connected apps (admin)

- `GET /api/apps` lists supported apps and their capabilities
- `GET|POST /api/connections`, `DELETE /api/connections/{id}`
- `GET /api/dashboard` checks every connection and returns its figures

Under `/api/connections/{id}`, depending on capability:

| Route | Capability |
| --- | --- |
| `POST /test` | all |
| `GET /library` | `library` |
| `GET /items/{item}` | `details` |
| `POST /episodes/monitored`, `POST /episodes/search` | `episodes` |
| `GET /lookup?q=` | `lookup` |
| `GET /options`, `POST /items` | `add` |
| `POST /items/{item}/monitored` | `monitor` |
| `POST /items/{item}/search` | `search` |
| `GET /queue` | `queue` |
| `POST /queue` with `{url, name, category}` | `add-url` |
| `POST /queue/{job}/pause` or `/resume`, `DELETE /queue/{job}` | `control` |
| `GET /calendar?start=&end=` | `calendar` |
| `GET /news-servers` | `news-servers` |
| `GET /stats` | `stats` |
| `GET /actions`, `POST /actions/{action}` | `actions` |
| `GET /sessions` | `sessions` |

### Built-in manager

| Routes | For |
| --- | --- |
| `/api/media` | Titles, search, episodes, monitoring, tags, releases, renaming |
| `/api/libraries`, `/api/folders`, `/api/library/identify` | Library folders |
| `/api/files`, `/api/wanted`, `/api/calendar` | Files on disk, missing items, dates |
| `/api/profiles`, `/api/quality-definitions`, `/api/naming` | Quality and names |
| `/api/indexers`, `/api/download-clients`, `/api/downloads`, `/api/blocklist` | Acquisition |
| `/api/import`, `/api/search-automation` | Manual import and automatic searches |
| `/api/migration/{source}`, `/api/collections` | Sonarr/Radarr and Emby |
| `/api/setup`, `/api/metadata`, `/api/providers` | Setup and TMDB |

### Playlists

- `GET|POST /api/playlists` with `{name, kind, url, username, password, guide_url, format}`
- `GET|POST|DELETE /api/playlists/{id}`, `POST /api/playlists/{id}/refresh`
- `GET /api/playlists/{id}/channels?q=&category=`
- `POST /api/playlists/{id}/channels` with `{channels, hidden, number_from}`
- `GET /api/playlists/{id}/guide-channels?q=`
- `POST /api/playlists/{id}/vpn` with `{location}` (admin)
- `GET|POST /api/playlists/{id}/categories` with `{name, hidden}`
- `POST /api/playlists/{id}/channels/{key}` to edit one channel
- `POST /api/playlists/{id}/merge` with `{channels: [key, key]}`
- `POST /api/playlists/{id}/channels/{key}/split` or `/automatic`
- `GET /api/playlists/{id}/guide?hours=`

Streams merge when they share a category and name and end in `FHD`, `HD`, `SD`
or `4K`. Untagged streams are never merged automatically. A channel carries a
`review` note when the merge looks doubtful. Playlists refresh every 12 hours.
A failed refresh keeps the channels already stored.

### VPN locations (admin)

- `GET|POST /api/vpn` with `{name, config}`
- `POST|DELETE /api/vpn/{id}`, `POST /api/vpn/{id}/test`

A paired TV gets sealed `/api/tv/stream/{ticket}` addresses for a VPN playlist,
so provider addresses and passwords stay on the server.

### Pairing a TV

1. TV: `POST /api/tv/pair/start` with `{name, platform}` (public). It shows
   `user_code` and a QR code of `verification_uri_complete`.
2. Person: `GET /api/pair/{user_code}`, then `POST /api/pair/approve` or
   `/deny` with `{user_code, name}`.
3. TV: polls `POST /api/tv/pair/token` with `{device_code}` (public) until it
   gets `access_token`.

The QR code opens the web app at `/link`, which shows the TV's name, platform and
address. Approve only a code you can see on your own TV.

Manage TVs and media servers with `GET /api/devices`, `POST|DELETE
/api/devices/{id}`, `GET|POST /api/media-servers`, `DELETE
/api/media-servers/{id}`.

### TV API (the TV's own token)

- `GET /api/tv/config`: playlists, media servers, whether the catalogue is on
- `GET /api/tv/playlists/{id}/channels`: stream addresses for each quality
- `GET /api/tv/playlists/{id}/categories`, `/guide?hours=`
- `POST /api/tv/playlists/{id}/channels/{key}` with `{favourite}`
- `DELETE /api/tv/session` unpairs

The packaged TV app loads from a file on the set, so `/api/tv/` and `/healthz`
allow requests from the `null` and `file://` origins. These routes use the TV's
token, never a cookie. No other route allows another origin.

## Secrets and addresses

App credentials, indexer keys, playlist addresses, stream lists, the TMDB key and
VPN files are encrypted. The key is `CINR_SECRET_KEY`, or a file CINR creates at
`/config/secret.key`. **Keep a copy**: database backups do not include it, and
they cannot be fully used without it.

Playlist addresses given by customers and viewers must be public. An
administrator may use home network addresses. Link-local addresses are always
refused.

Set `CINR_PUBLIC_URL` to the address people use, so QR codes are right.
Restoring a backup signs out every session, app and TV.
