# Installing CINR

CINR is one container with the web app inside and a SQLite database in
`/config`. It is in alpha: start with separate media and download folders.

## Pick a method

| Method | Use it for | Guide |
| --- | --- | --- |
| `compose.nas-image.yaml` | A NAS or Linux box, ready-made image | [NAS](NAS.md) |
| `compose.coolify.yaml` | Coolify, building from this repository | [Coolify](COOLIFY.md) |
| `compose.nas.yaml` | Building from source with folders on disk | [Below](#build-from-source) |
| `compose.yaml` + `compose.dev.yaml` | Development | [Below](#development-stack) |

If you are unsure, use the NAS guide.

## Build from source

Needs Docker with Compose v2 on AMD64 or ARM64, and internet access while
building.

```sh
git clone https://github.com/CINR-IO/cinr.git /path/to/cinr/source
cd /path/to/cinr/source
mkdir -p ../config ../media/tv ../media/movies ../downloads
sudo chown -R 1000:1000 ../config ../media ../downloads
cp .env.example .env
chmod 600 .env
```

The folders sit beside the source: `config`, `media` and `downloads`. Run
`chown` only on new folders. Edit `.env`: set a password, and `CINR_BIND` if you
want to reach CINR from other devices. If you use a user other than 1000, set
`CINR_UID` and `CINR_GID` to match the folders.

```sh
docker compose -f compose.nas.yaml up -d --build
docker compose -f compose.nas.yaml ps
```

Use `compose.nas.yaml` on its own. Open `http://127.0.0.1:18080` and sign in as
`admin`. From another computer, set `CINR_BIND` or use an SSH tunnel:

```sh
ssh -N -L 18080:127.0.0.1:18080 USERNAME@your-server
```

## Development stack

Uses its own named volumes for media, downloads and config.

```sh
cp .env.example .env    # set a password
docker compose -p cinr-test -f compose.yaml -f compose.dev.yaml up -d --build
```

`compose.yaml` on its own mounts the sample files in `test-media` read-only.

## Settings

Set these in `.env` or your compose file, then recreate the container.

| Setting | What it does |
| --- | --- |
| `CINR_PASSWORD` | Creates the `admin` account on first start, 16–72 characters. If unset, the first visitor creates it. Changing it later does not reset the password. |
| `PUID`, `PGID` | Image install: the user CINR runs as |
| `CINR_UID`, `CINR_GID` | `compose.yaml` and `compose.nas.yaml`: the user the container runs as |
| `CINR_BIND` | `compose.yaml` and `compose.nas.yaml`: host address to listen on |
| `CINR_SECURE_COOKIE` | `true` or `false`. If unset, CINR detects HTTPS |
| `CINR_PUBLIC_URL` | Address used in TV pairing QR codes |
| `CINR_SECRET_KEY` | Encrypts stored credentials. If unset, CINR creates `/config/secret.key` |
| `TMDB_API_KEY` | Metadata. Can instead be entered in the web app |
| `SONARR_URL`, `SONARR_API_KEY`, `RADARR_URL`, `RADARR_API_KEY` | Sources to move from |
| `EMBY_URL`, `EMBY_API_KEY` | Library refresh and collections |
| `CINR_MEDIA_ROOT`, `CINR_DOWNLOAD_ROOT` | Folders inside the container, `/data` and `/downloads` by default |
| `TZ` | Time zone |

## Check it works

- The container is healthy and `/healthz` answers `ok`.
- You can sign in, and a viewer account cannot change settings.
- A restart keeps your settings.
- A backup downloads from **Settings > Backup**, and you have a copy of
  `secret.key` or `CINR_SECRET_KEY`.

Then set up [series and films](MANAGER.md).

## Update

Download a [backup](backup.md) first. Keep the same compose file and folders.

- **Ready-made image:** pull the new image and recreate the project.
- **Coolify:** redeploy.
- **From source:** `git pull --ff-only`, then
  `docker compose -f compose.nas.yaml up -d --build`.

`restart` does not apply changed settings; `up -d` does. `down -v` deletes named
volumes, so do not use it to update. An older version may not open a newer
database, so keep the backup.

## Troubleshooting

| What you see | Fix |
| --- | --- |
| `permission denied` in the log | Make the folders belong to the user CINR runs as |
| Port already in use | Change the host port; keep 8080 inside |
| Cannot reach the page | Check the port, firewall and `CINR_BIND` |
| Sign-in loops over HTTP | Set `CINR_SECURE_COOKIE=false` and recreate |
| Password unchanged after editing `.env` | It only applies when the account is first created |
| Configuration is in use | Another CINR is using the same config folder; stop it |
| A library folder is rejected | Use an existing folder under `/data`, not a link, not inside another library |
| A download client fails | Use an address the container can reach, not `localhost` |
| SABnzbd refuses the address | Add the name, such as `sabnzbd`, to `host_whitelist` under Config, Special, or use the NAS IP address |
| SABnzbd puts a download in the default category | Create the category in SABnzbd first; it ignores ones it does not know |
| A finished download is not found | Check both containers see the file, and the [path mapping](MANAGER.md#download-clients) |
| A release is rejected | Check its size, the profile's order and scoring, and the existing file's quality |

For HTTPS, put a reverse proxy in front of port 18080. Do not forward the plain
HTTP port to the internet.
