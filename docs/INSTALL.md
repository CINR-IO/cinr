# Installing CINR

CINR is one container with the web app inside and a SQLite database in
`/config`. It is in alpha.

## Pick a method

| Method | Use it for | Guide |
| --- | --- | --- |
| `compose.nas-image.yaml` | A NAS or Linux box, ready-made image | [NAS](NAS.md) |
| `compose.coolify.yaml` | Coolify, building from this repository | [Coolify](COOLIFY.md) |
| `compose.yaml` | Building from source | [Below](#build-from-source) |

If you are unsure, use the NAS guide.

## Build from source

Needs Docker with Compose v2 on AMD64 or ARM64, and internet access while
building.

```sh
git clone https://github.com/CINR-IO/cinr.git
cd cinr
cp .env.example .env
docker compose up -d --build
```

Open `http://127.0.0.1:18080` and create your account. To reach CINR from other
devices, set `CINR_BIND` in `.env`, or use an SSH tunnel:

```sh
ssh -N -L 18080:127.0.0.1:18080 USERNAME@your-server
```

## Settings

Set these in `.env` or your compose file, then recreate the container.

| Setting | What it does |
| --- | --- |
| `CINR_PASSWORD` | Creates the `admin` account on first start, 16–72 characters. If unset, the first visitor creates it. Changing it later does not reset the password. |
| `PUID`, `PGID` | Image install: the user CINR runs as |
| `CINR_UID`, `CINR_GID` | `compose.yaml`: the user the container runs as |
| `CINR_BIND` | `compose.yaml`: host address to listen on |
| `CINR_SECURE_COOKIE` | `true` or `false`. If unset, CINR detects HTTPS |
| `CINR_PUBLIC_URL` | Address used in TV pairing QR codes |
| `CINR_SECRET_KEY` | Encrypts saved logins and VPN files. If unset, CINR creates `/config/secret.key` |
| `TZ` | Time zone |

## Check it works

- The container is healthy and `/healthz` answers `ok`.
- You can sign in, add a playlist and link a TV.
- A restart keeps your settings.
- A backup downloads from **Settings > Backup**, and you have a copy of
  `secret.key` or `CINR_SECRET_KEY`.

To try it without a provider, add an **M3U link** playlist with this address.
Nine entries should appear as five channels:

`https://raw.githubusercontent.com/CINR-IO/cinr/main/docs/samples/test-playlist.m3u`

## Update

Download a [backup](backup.md) first. Keep the same compose file and `/config`.

- **Ready-made image:** pull the new image and recreate the project.
- **Coolify:** redeploy.
- **From source:** `git pull --ff-only`, then `docker compose up -d --build`.

`restart` does not apply changed settings; `up -d` does. `down -v` deletes named
volumes, so do not use it to update.

**From the media manager version:** your accounts, playlists, channel edits, TVs
and VPN files carry over. Series, films, downloads and connected apps are gone
from CINR; your media files are not touched. Remove the media and download
folders, and any extra network, from your compose file.

## Troubleshooting

| What you see | Fix |
| --- | --- |
| `permission denied` in the log | Make the config folder belong to the user CINR runs as |
| Port already in use | Change the host port; keep 8080 inside |
| Cannot reach the page | Check the port, firewall and `CINR_BIND` |
| Sign-in loops over HTTP | Set `CINR_SECURE_COOKIE=false` and recreate |
| Password unchanged after editing `.env` | It only applies when the account is first created |
| Configuration is in use | Another CINR is using the same config folder; stop it |
| The TV cannot connect | Use an address the TV can reach, not `localhost` |

For HTTPS, put a reverse proxy in front of port 18080. Do not forward the plain
HTTP port to the internet.
