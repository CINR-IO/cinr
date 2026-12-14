# Backend

How CINR's server is put together, and the API the web app and TV apps build on.

## Layout

| Package | What it owns |
| --- | --- |
| `internal/auth` | Accounts, roles, web sessions, app tokens, sign-in limits |
| `internal/livetv` | Playlists (M3U and Xtream), channels, guide |
| `internal/channels` | Merging FHD, HD and SD streams into one channel |
| `internal/pairing` | TV pairing, paired TVs and the TV API |
| `internal/vpn` | WireGuard locations and the tunnels used for live TV |
| `internal/relay` | Passes VPN playlist streams through CINR to a TV |
| `internal/secrets` | Encryption of stored secrets |
| `internal/outbound` | Requests to addresses that users type in |
| `internal/web` | Small HTTP helpers |
| root package | Startup, backups and the activity log |

## Accounts

The first visitor creates the `admin` account, unless `CINR_PASSWORD` already did.

| Role | Can |
| --- | --- |
| `admin` | Everything, and act for another account with `?owner=name` on playlist and TV routes |
| `customer` | Manage their own playlists and TVs |

`viewer` accounts made by earlier versions still work and behave like `customer`.

Accounts are created by an administrator. There is no open sign-up.

The web app signs in at `POST /login` and gets a cookie; every change must also
send an `X-CINR-Action` header. Other apps call `POST /api/auth/token` with
`{username, password, label}` and send `Authorization: Bearer <token>`.

## API

All routes need a signed-in account unless marked public.

### Accounts and the server

- `GET /healthz` (public)
- `GET /api/me`, `POST /api/logout`
- `POST /api/auth/token` (public), `GET /api/tokens`, `DELETE /api/tokens/{id}`
- `GET|POST /api/users`, `DELETE /api/users/{name}` (admin)
- `GET /api/audit`, `POST /api/backup` (admin)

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

Manage TVs with `GET /api/devices` and `POST|DELETE /api/devices/{id}`.

### TV API (the TV's own token)

- `GET /api/tv/config`: the account, this TV and its playlists
- `GET /api/tv/playlists/{id}/channels`: stream addresses for each quality
- `GET /api/tv/playlists/{id}/categories`, `/guide?hours=`
- `POST /api/tv/playlists/{id}/channels/{key}` with `{favourite}`
- `DELETE /api/tv/session` unpairs

The packaged TV app loads from a file on the set, so `/api/tv/` and `/healthz`
allow requests from the `null` and `file://` origins. These routes use the TV's
token, never a cookie. No other route allows another origin.

## Secrets and addresses

Playlist addresses and logins, stream lists and VPN files are encrypted. The key is `CINR_SECRET_KEY`, or a file CINR creates at
`/config/secret.key`. **Keep a copy**: database backups do not include it, and
they cannot be fully used without it.

Playlist addresses given by users must be public. An
administrator may use home network addresses. Link-local addresses are always
refused.

Set `CINR_PUBLIC_URL` to the address people use, so QR codes are right.
Restoring a backup signs out every session, app and TV.
