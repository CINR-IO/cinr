# CINR — UGREEN NAS / Docker installation

This guide installs CINR on a **UGREEN DXP4800 Plus running UGOS Pro**, in:

```text
/volume2/docker/cinr-dev
```

The example NAS address is **192.168.0.18**. Change it wherever necessary if your NAS has another address. CINR will be available at:

**http://192.168.0.18:18080**

## 1. Current status and installation scope

CINR is still under alpha development. Its tested core includes catalogue/metadata, profiles, indexer and downloader adapters, imports, migration, Emby collections, authentication and recovery. Remaining limitations are listed in [ALPHA_IMPLEMENTATION.md](ALPHA_IMPLEMENTATION.md).

This installation uses a separate Compose project and **only new development folders**. It does not mount `/volume3/data/media` or change your existing Sonarr, Radarr, Prowlarr, SABnzbd, qBittorrent or Emby containers. Keep existing services running as they are.

The supplied `compose.nas.yaml` is a **standalone file**. Use it by itself, rather than merging it with the default `compose.yaml` or `compose.dev.yaml`.

There is no published container image assumed by these instructions. Docker builds the application from the repository and tags the result `cinr:local`. GitHub CI has verified AMD64/ARM64 builds; this guide has not been executed on your physical NAS.

## 2. Prerequisites

- Install and open **Docker** from UGOS Pro **App Center**.
- Have an administrator NAS account and space on Volume 2 for source, build layers, config and test files. Temporary build layers and copied media need additional free space.
- Allow the NAS outbound access to GitHub, container registries and package registries during the build; TMDB access is needed for metadata.
- Obtain a [TMDB API key](https://www.themoviedb.org/settings/api). CINR currently expects the **API key for v3 authentication**, rather than the long API Read Access Token.
- Enable SSH in the UGOS Pro Control Panel's Terminal settings if using the recommended terminal installation. Menu labels can differ between UGOS versions.

From your Mac/PC terminal, connect using your NAS account:

```sh
ssh YOUR_NAS_USERNAME@192.168.0.18
```

Check Docker and Compose:

```sh
sudo docker version
sudo docker compose version
```

Use the Docker app's supported Compose installation. If `docker compose` is unavailable, check the Docker app installation/version before continuing. CINR does not require Go or Node installed directly on the NAS: the Dockerfile builds both components.

## 3. Folder layout and permissions

The installation separates source code from persistent data:

| NAS folder | Container path | Purpose |
|---|---|---|
| `/volume2/docker/cinr-dev/source` | Build context only | Repository, Dockerfile, Compose and `.env` |
| `/volume2/docker/cinr-dev/config` | `/config` | SQLite database, sessions, saved settings and backups |
| `/volume2/docker/cinr-dev/media/tv` | `/data/tv` | Isolated TV library |
| `/volume2/docker/cinr-dev/media/movies` | `/data/movies` | Isolated movie library |
| `/volume2/docker/cinr-dev/downloads` | `/downloads` | Isolated completed-download/import sources |

Create the parent directory, then give your SSH account ownership of the **new source directory**:

```sh
sudo mkdir -p /volume2/docker/cinr-dev/source
sudo chown "$(id -u):$(id -g)" /volume2/docker/cinr-dev/source
```

The following commands give the CINR container user, UID/GID **1000:1000**, access to the new test data folders:

```sh
sudo mkdir -p /volume2/docker/cinr-dev/config
sudo mkdir -p /volume2/docker/cinr-dev/media/tv
sudo mkdir -p /volume2/docker/cinr-dev/media/movies
sudo mkdir -p /volume2/docker/cinr-dev/downloads
sudo chown -R 1000:1000 /volume2/docker/cinr-dev/config
sudo chown -R 1000:1000 /volume2/docker/cinr-dev/media
sudo chown -R 1000:1000 /volume2/docker/cinr-dev/downloads
sudo chmod 700 /volume2/docker/cinr-dev/config
sudo chmod 755 /volume2/docker/cinr-dev/media
sudo chmod 755 /volume2/docker/cinr-dev/media/tv
sudo chmod 755 /volume2/docker/cinr-dev/media/movies
sudo chmod 755 /volume2/docker/cinr-dev/downloads
```

These commands are restricted to the development tree. Do not substitute your production media folders. If you choose a different container UID/GID, use those IDs consistently in the permissions above and in `.env`. `CINR_UID`/`CINR_GID` are Compose settings; this image does not use LinuxServer's `PUID`/`PGID` mechanism.

## 4. Download the source

If `git` is available, clone into the **empty** source directory:

```sh
git clone --branch main https://github.com/CINR-IO/cinr.git /volume2/docker/cinr-dev/source
cd /volume2/docker/cinr-dev/source
```

If Git is unavailable:

1. On your computer, open [CINR on GitHub](https://github.com/CINR-IO/cinr).
2. Choose **Code → Download ZIP** and extract it.
3. Copy the extracted repository's contents into `/volume2/docker/cinr-dev/source` using the NAS file manager or an SMB share. Avoid an extra nested `cinr-main` folder.
4. Include dotfiles such as `.dockerignore` and `.env.nas.example`.

Verify the important files from SSH:

```sh
cd /volume2/docker/cinr-dev/source
ls Dockerfile compose.nas.yaml frontend/package-lock.json go.sum
```

## 5. Configure the environment

Create the local environment file:

```sh
cp .env.nas.example .env
chmod 600 .env
```

Edit `.env` with a text editor, for example:

```sh
vi .env
```

Set at least these values:

```dotenv
CINR_BIND=192.168.0.18
CINR_UID=1000
CINR_GID=1000
CINR_PASSWORD=PUT_YOUR_UNIQUE_RANDOM_PASSWORD_HERE
TMDB_API_KEY=PUT_YOUR_TMDB_V3_API_KEY_HERE
CINR_SECURE_COOKIE=false
SONARR_URL=
SONARR_API_KEY=
RADARR_URL=
RADARR_API_KEY=
EMBY_URL=
EMBY_API_KEY=
```

- Use a unique administrator password of **16–72 bytes**. A 48-character hexadecimal password can be generated with `openssl rand -hex 24` if OpenSSL is installed. Store it in your password manager.
- The placeholder password is rejected by CINR. `.env` files can be changed by Compose interpolation; hexadecimal passwords avoid `$` escaping issues.
- The initial username is **`admin`**. The password is saved as a hash in the database on first startup. Changing `CINR_PASSWORD` later does **not** reset an existing administrator password.
- Leave migration and Emby credentials blank for the initial installation.
- Keep `CINR_SECURE_COOKIE=false` for direct **HTTP** access. Use `true` when accessing the app through HTTPS.
- `CINR_BIND=192.168.0.18` exposes port 18080 on that LAN address. The IP must belong to the NAS. Do not forward this development port on your router.

For access only through an SSH tunnel, set `CINR_BIND=127.0.0.1` instead. On your computer use:

```sh
ssh -N -L 18080:127.0.0.1:18080 YOUR_NAS_USERNAME@192.168.0.18
```

Then open **http://127.0.0.1:18080** while the tunnel is connected.

## 6. Build and start

Run from the source directory. Use the same project name and Compose file for all later commands:

```sh
cd /volume2/docker/cinr-dev/source
sudo docker compose -p cinr-dev -f compose.nas.yaml config -q
sudo docker compose -p cinr-dev -f compose.nas.yaml up -d --build
sudo docker compose -p cinr-dev -f compose.nas.yaml ps
sudo docker compose -p cinr-dev -f compose.nas.yaml logs --tail=100 cinr
```

The first build downloads dependencies, compiles the frontend, runs backend tests and compiles the Go server. Allow it to finish; build duration depends on NAS resources and internet access.

`config -q` validates the configuration without displaying the expanded secrets. Avoid sharing unrestricted `docker compose config` output because it can include API keys and passwords.

Check health from the NAS:

```sh
curl -fsS http://192.168.0.18:18080/healthz
```

Use `127.0.0.1` in this command if you chose loopback binding. The expected response is `ok`. The container may take several health-check intervals to show **healthy**.

### Using the UGREEN Docker app

After starting through SSH, open Docker and inspect its Project/Container views. UGOS versions differ in how externally created Compose projects are displayed; do not create a duplicate deployment if CINR is already running.

For a GUI-managed project, use **Docker → Project → Create**, set the project name to `cinr-dev`, choose the repository's `source` directory as the working directory and select `compose.nas.yaml` if that option is available. If using a YAML editor, paste that file's contents and retain the same working directory. Ensure `.env` values are loaded, or enter the variables through the GUI's supported environment controls.

The build context must be the repository root containing `Dockerfile`, `go.mod` and `frontend`. A Compose file pasted into an unrelated empty folder cannot build CINR. If your Docker app cannot configure the build context or load the environment file, use the SSH procedure above and manage the resulting container in the app.

## 7. First login and libraries

1. Open **http://192.168.0.18:18080** and sign in as `admin` using your chosen password.
2. Complete the initial setup wizard. A temporary mixed library at `/data` is suitable for finishing the wizard.
3. Open **Settings → Libraries**. Replace the temporary mixed `/data` entry with these two entries, then save:

| Name | Directory entered in CINR | Type |
|---|---|---|
| TV | `/data/tv` | `television` |
| Movies | `/data/movies` | `movies` |

Do not keep `/data` alongside `/data/tv` and `/data/movies`: overlapping libraries are rejected. Paths entered in CINR are **container paths**, not NAS host paths.

4. Open Television and Movies and create a quality profile for each module before adding or identifying content. For a simple initial profile, allow `WEB-DL 1080p`, use that as the cutoff and set appropriate size limits. Leave upgrades disabled until you want them.
5. Use Copy as the initial import method in **Settings → Import naming**. Hardlinks are available when the source and destination support them on the same filesystem; separate Docker bind mounts/filesystem arrangements can prevent linking.
6. Choose Light, Dark or System appearance using the header control.

## 8. Existing test media and manual import

Use a few **copies** of media you own or are authorised to use. Do not move original files out of the live library.

To catalogue existing test media, place copies in the development `media/tv` or `media/movies` folders. In the matching CINR module, choose the root and profile, then use **Identify configured root**.

For an import test, place a copy inside the development downloads folder. Use a normal release-style filename, for example:

```text
Example.Show.S01E01.1080p.WEB-DL.mkv
Example.Movie.2025.1080p.WEB-DL.mkv
```

These are filename examples; the actual title must match the catalogue entry.

In Settings, choose **Manual import**, select the catalogue title and enter the **container** source path, such as `/downloads/Example.Movie.2025.1080p.WEB-DL.mkv`. Preview before applying.

Imports retain the download source, validate actual file size and verify checksums. Published files receive a release identifier in the name. Earlier versions are retained rather than silently replaced. Ambiguous, multi-episode and unidentified-quality cases may be rejected pending the remaining review workflows.

## 9. Indexers and Prowlarr

Open **Indexers**, create an entry, save it and use **Test connection**.

| Field | What to enter |
|---|---|
| API endpoint | The complete Newznab/Torznab API endpoint without query parameters |
| API key | The key for that indexer or Prowlarr endpoint |
| Protocol | Usenet for Newznab; Torrent for Torznab |
| Category IDs | The categories appropriate to the indexer; common parent categories are 2000 for movies and 5000 for TV |
| Enabled | Enable only the entries you intend CINR to search |

A Prowlarr endpoint commonly has a path such as `http://PROWLARR_HOST:9696/1/api`; **copy the actual endpoint for the indexer from your own Prowlarr installation**. The numeric ID is installation-specific. Do not append `?apikey=...` to the URL; enter the key separately.

Prowlarr API endpoints are an optional way to use its configured indexers. CINR does not require Prowlarr and these steps do not add a native Prowlarr application-sync integration.

## 10. Download clients and path mapping

CINR delegates downloading to SABnzbd or qBittorrent. It does not include a native downloader. Keep automatic missing searches disabled until paths and profiles are correct.

For initial development, use **separate test downloader instances**. This guide does not create, restart or reconfigure your existing clients.

In CINR **Downloads**, add a client:

| Setting | SABnzbd | qBittorrent |
|---|---|---|
| URL | `http://TEST_SAB_HOST:8080` | `http://TEST_QBIT_HOST:8080` |
| Authentication | API key | Web UI username and password |
| Category | Dedicated category, e.g. `cinr-test` | Dedicated category, e.g. `cinr-test` |

Use the ports actually published by those test instances. Save and test the connection. **`localhost` inside CINR means the CINR container**, not the NAS or another container. Use a reachable host IP/published port or a service name on an intentionally shared Docker network.

A category alone does not isolate filesystem access: the downloader's completed files must live in the dedicated development downloads folder.

### Correct shared-path example

Suppose your **test** downloader mounts:

```yaml
- /volume2/docker/cinr-dev/downloads:/test-downloads
```

and reports a completed file at:

```text
/test-downloads/complete/Example.Movie.2025.1080p.WEB-DL.mkv
```

CINR sees the same host file at:

```text
/downloads/complete/Example.Movie.2025.1080p.WEB-DL.mkv
```

Configure the client entry in CINR:

| Mapping field | Value |
|---|---|
| Remote download prefix | `/test-downloads` |
| Local download prefix | `/downloads` |

If the test downloader already reports `/downloads/...` and both containers map that path to the same development folder, no prefix mapping is needed. Mapping a path does not copy files between hosts or mount an inaccessible remote filesystem.

CINR polls configured clients approximately every 30 seconds. It tracks jobs submitted by CINR; it does not adopt every unrelated historical downloader job. Completed torrent downloads can continue seeding because CINR retains the source. Queue errors appear in Downloads. **Stop tracking** stops CINR tracking and retains the external job/files.

## 11. Read-only Sonarr/Radarr migration

Migration is optional. CINR can be used without it.

To enable discovery, edit `.env` and set the source base URLs and API keys. Examples of base URL shape are `http://SOURCE_HOST:8989` for Sonarr and `http://SOURCE_HOST:7878` for Radarr; use your actual published ports. Then recreate CINR:

```sh
sudo docker compose -p cinr-dev -f compose.nas.yaml up -d
```

In Settings:

1. Choose Sonarr or Radarr and discover settings.
2. Map each source root to its equivalent **isolated CINR container root**.
3. Preview titles, profiles, existing-title conflicts and rule warnings.
4. Resolve blocking mapping issues and review any unsupported settings before importing the preview.

Example mapping:

| Root reported by source | CINR destination root |
|---|---|
| `/data/media/tv` | `/data/tv` |
| `/data/media/movies` | `/data/movies` |

Use the source's actual reported paths, which may differ from those examples. Migrating catalogue/settings does not copy the source's media. Existing file associations are accepted only where the corresponding files are actually accessible in the mapped development paths; copy a small representative test subset separately if needed.

Source discovery uses GET requests. The import transaction writes to CINR's own database, preserving the source installation. Unsupported compound custom-format conditions and advanced naming tokens are preserved and flagged for review rather than silently approximated.

## 12. Emby and streaming-service collections

For initial integration, use an isolated test Emby instance with access only to the development media folder. Configure its libraries for that test mount. Set `EMBY_URL` and `EMBY_API_KEY` in `.env`, then recreate CINR using `up -d` as above.

The normal Emby HTTP service uses port 8096, but use the port actually published by the test instance. Set the base server URL rather than the `/web` browser URL. CINR can request an Emby library refresh after a successful import, so configuring Emby enables a write operation on that server.

In **Collections**:

1. Test the Emby connection.
2. Choose a region, such as GB, and a streaming provider.
3. Create a collection and refresh membership.
4. Preview the additions/removals for Emby.
5. Publish only the reviewed preview.

Availability comes from regional TMDB provider data, separately from a programme's original network. Membership derives from CINR's catalogue. Emby publication matches that catalogue to the test Emby library and only manages collections CINR created and recorded. Collection member removals do not delete media files.

## 13. Automatic searches

In **Settings → Automatic missing searches**, select the desired download clients, then explicitly enable automatic acquisition when appropriate.

The worker runs approximately every 15 minutes. It requires monitored catalogue entries, refreshed episode metadata for TV, enabled indexers and compatible quality/client settings. Profiles needing migration review remain blocked. You can run a cycle manually from the same section.

## 14. Everyday commands

Run these from `/volume2/docker/cinr-dev/source`:

```sh
# Status
sudo docker compose -p cinr-dev -f compose.nas.yaml ps

# Recent logs
sudo docker compose -p cinr-dev -f compose.nas.yaml logs --tail=200 cinr

# Follow logs; Ctrl+C exits log viewing, not the container
sudo docker compose -p cinr-dev -f compose.nas.yaml logs -f cinr

# Restart without changing the environment
sudo docker compose -p cinr-dev -f compose.nas.yaml restart cinr

# Apply changes to .env / Compose by recreating when needed
sudo docker compose -p cinr-dev -f compose.nas.yaml up -d

# Stop, retaining the container and bind-mounted data
sudo docker compose -p cinr-dev -f compose.nas.yaml stop cinr

# Start a stopped container
sudo docker compose -p cinr-dev -f compose.nas.yaml start cinr

# Remove this project's containers/network; bind-mounted data remains
sudo docker compose -p cinr-dev -f compose.nas.yaml down
```

The `cinr-dev` project name keeps these operations separate from your existing `media-stack` project. Avoid global pruning commands or deleting the development data folders when updating.

## 15. Updating CINR

Create a database snapshot first through **Settings → Backup → Download database snapshot** and keep a copy outside this development tree. Record the current commit and retain the current image as a rollback reference:

```sh
cd /volume2/docker/cinr-dev/source
git rev-parse HEAD
sudo docker image tag cinr:local cinr:before-update
git pull --ff-only origin main
sudo docker compose -p cinr-dev -f compose.nas.yaml config -q
sudo docker compose -p cinr-dev -f compose.nas.yaml up -d --build
sudo docker compose -p cinr-dev -f compose.nas.yaml ps
sudo docker compose -p cinr-dev -f compose.nas.yaml logs --tail=100 cinr
```

Use Git commands only if the source was cloned with Git. With a ZIP installation, replace the source with a fresh extracted repository while preserving your private `.env` file and all sibling data folders. Ensure hidden files are copied too. Rebuild afterwards.

`docker compose pull` alone does not update this local-source build. Preserve the tested image and pre-update backup together: an older image is not guaranteed to understand a database changed by a newer release. A rollback may require both the matching older source/image and the corresponding pre-update database snapshot; do not blindly downgrade the running database.

## 16. Backups and safe restore

CINR creates database snapshots after each 24 hours of continuous uptime and keeps the newest **14 snapshot files**, including manually generated snapshots. It is not a fixed calendar-time schedule. A fresh installation therefore needs a manual snapshot if you want an immediate backup.

Database snapshots live on the NAS at:

```text
/volume2/docker/cinr-dev/config/backups
```

They contain database state, not media payloads. Separately protect your `.env` and media/download data as needed. Treat configuration backups as private because the database can contain service credentials.

List available snapshots:

```sh
cd /volume2/docker/cinr-dev/source
sudo ls -lh /volume2/docker/cinr-dev/config/backups
```

The CLI accepts a timestamped filename such as `cinr-20261202T140000.123456789.db`. Use a filename that actually exists. The UI download may use the generic filename `cinr-backup.db`; for CLI restore, prefer the original timestamped copy retained in `config/backups`.

To restore:

```sh
sudo docker compose -p cinr-dev -f compose.nas.yaml stop cinr
sudo docker compose -p cinr-dev -f compose.nas.yaml run --rm --no-deps cinr restore cinr-REPLACE_WITH_ACTUAL_TIMESTAMP.db
sudo docker compose -p cinr-dev -f compose.nas.yaml up -d
```

**Only run the final `up -d` command after restore reports success.** These are separate commands deliberately: inspect any failure before proceeding. The restore validates the backup, creates a pre-restore snapshot when possible and clears sessions, so sign in again afterwards. The shared configuration-volume lock refuses restore while another CINR process is using the same config directory.

Never remove `cinr.db-wal` or `cinr.db-shm` manually while the service is running. Do not copy only the live `cinr.db` as a substitute for a supported snapshot.

## 17. Troubleshooting

| Symptom | Check / action |
|---|---|
| Build says Dockerfile or package files are missing | The build working directory must be the full `source` repository, not its parent or an empty GUI project folder. |
| `npm ci` reports a lock mismatch | Ensure source and lockfiles came from the same commit. Update/rebuild the complete checkout; do not delete lockfiles as a workaround. |
| Bind error / cannot assign requested address | `CINR_BIND` must be an IP actually assigned to the NAS. Check for an old NAS IP in `.env`. |
| Port 18080 already allocated | Use an unused host port by changing only the left-hand `18080` in the Compose port mapping. Container port remains 8080. |
| Page inaccessible remotely | Check `ps`, logs, LAN IP/port and the NAS firewall. Loopback binding needs an SSH tunnel. |
| Login loops over HTTP | Set `CINR_SECURE_COOKIE=false`, then apply with `up -d`; secure cookies require HTTPS. |
| Password rejected after changing `.env` | Bootstrap password changes do not reset the already stored administrator hash. Do not delete your database to troubleshoot this casually. |
| Database readonly / permission denied | `/config` must be a writable bind mount owned by the configured container UID/GID; check UGOS ACLs as well as Unix permissions. |
| `configuration is in use` | Another CINR process is using the same config folder. Stop it before restore; do not share one config directory between two servers. |
| Root folder rejected | Use existing container paths under `/data`, without symlinks or overlapping parent/child libraries. |
| Metadata unavailable | Check the TMDB v3 API key, NAS DNS/outbound HTTPS and logs. Recreate after changing `.env`. |
| Client works in a browser but CINR cannot connect | Use its reachable host/published port, not `localhost`; verify authentication and category. |
| Completed download cannot be imported | Confirm the same physical file is mounted into CINR under `/downloads`, and that the remote prefix mapping is correct. |
| Hardlink failure | Use Copy initially. Hardlinks depend on filesystem and mount support, not just similar-looking folder names. |
| Quality rejection | Review size limits, actual file size/runtime, profile ordering and custom formats. Unknown existing quality requires review. |
| Migration rule needs review | Unsupported conditions are preserved but blocked; adapt the native profile explicitly before enabling acquisition. |
| Restore failed / pending restore file exists | Keep CINR stopped and inspect the error. Do not delete pending restore state or retry blindly. |

## 18. Optional private HTTPS access

Direct LAN access on port 18080 is enough for development. If you later intentionally configure a private reverse proxy, proxy to the NAS's published CINR port, use a hostname you control and set `CINR_SECURE_COOKIE=true` when accessing through HTTPS. Recreate CINR after changing the setting.

This guide does not modify your existing Nginx Proxy Manager, router, Cloudflare records or `cinr.io` domain.

## Reference documentation

- [UGREEN Docker app overview](https://support.ugnas.com/detail/article/en-US/236)
- [UGREEN SSH access](https://support.ugnas.com/detail/article/en-US/481)
- [Docker Compose CLI](https://docs.docker.com/reference/cli/docker/compose/)
- [Docker Compose build specification](https://docs.docker.com/reference/compose-file/build/)
- [Docker environment interpolation](https://docs.docker.com/compose/how-tos/environment-variables/variable-interpolation/)
- [CINR implementation status](ALPHA_IMPLEMENTATION.md)
