# UGREEN NAS installation

This guide installs CINR on a Docker-capable UGREEN NAS running UGOS Pro. The
bind-mounted storage layout also works on other Linux Docker hosts. CINR remains
under alpha development; use isolated libraries during evaluation.

## Conventions

Replace these placeholders before running commands:

| Placeholder | Meaning |
|---|---|
| `nas.example` | The NAS hostname or IP address |
| `USERNAME` | An administrator account with SSH access |
| `/path/to/persistent/cinr` | A new CINR directory on a persistent storage volume |
| `SOURCE_HOST`, `TEST_SAB_HOST`, `TEST_QBIT_HOST`, `TEST_EMBY_HOST` | Addresses of services intentionally configured for evaluation |

Example hostnames do not resolve to services provided by CINR. Loopback addresses
such as `127.0.0.1` have their normal networking meaning and are usable defaults.
Container paths `/config`, `/data` and `/downloads` are fixed by the example Compose
configuration; they are not host storage locations.

## 1. Prerequisites

- Install and open **Docker** from the UGOS Pro **App Center**.
- Have sufficient persistent storage for source, build layers, configuration and
  copied test media. Imports and temporary build layers need additional free space.
- Enable SSH in the Control Panel's Terminal settings if using the terminal workflow.
  Menu labels vary between UGOS versions.
- Obtain a [TMDB API key](https://www.themoviedb.org/settings/api). CINR expects the
  API key for v3 authentication, not the long API Read Access Token.
- Allow outbound access to GitHub, image/package registries during builds and to
  the metadata/indexer services being used.

Connect from a computer terminal:

```sh
ssh USERNAME@nas.example
```

Check the Docker app's supported CLI installation:

```sh
sudo docker version
sudo docker compose version
```

Docker Compose v2 and image build support are required. Go and Node are built
inside the Docker image and do not need to be installed directly on the NAS.
No published CINR image is assumed: the source is built locally as `cinr:local`.

## 2. Choose persistent storage

In the NAS SSH session, set the installation directory to a **new location** on a
persistent volume. Replace the example value first:

```sh
export CINR_DIR=/path/to/persistent/cinr
```

Reuse this value in later SSH sessions. Do not use a temporary directory or the
NAS operating system's non-persistent application area.

| Host directory | Container path | Purpose |
|---|---|---|
| `$CINR_DIR/source` | Build context only | Repository, Dockerfile, Compose and private `.env` |
| `$CINR_DIR/config` | `/config` | SQLite database, sessions, settings and snapshots |
| `$CINR_DIR/media/tv` | `/data/tv` | Evaluation TV library |
| `$CINR_DIR/media/movies` | `/data/movies` | Evaluation movie library |
| `$CINR_DIR/downloads` | `/downloads` | Completed download/import sources |

Create the source directory and give the SSH account ownership:

```sh
sudo mkdir -p "$CINR_DIR/source"
sudo chown "$(id -u):$(id -g)" "$CINR_DIR/source"
```

The following example uses container UID/GID `1000:1000`. Choose appropriate IDs for
access to the new data directories and use the same values in `.env`:

```sh
sudo mkdir -p "$CINR_DIR/config" "$CINR_DIR/media/tv" "$CINR_DIR/media/movies" "$CINR_DIR/downloads"
sudo chown -R 1000:1000 "$CINR_DIR/config" "$CINR_DIR/media" "$CINR_DIR/downloads"
sudo chmod 700 "$CINR_DIR/config"
sudo chmod 755 "$CINR_DIR/media" "$CINR_DIR/media/tv" "$CINR_DIR/media/movies" "$CINR_DIR/downloads"
```

Apply these commands only to the new CINR evaluation tree. UGOS ACLs may also need
to permit the selected IDs. `CINR_UID`/`CINR_GID` configure Compose's container user;
this image does not use the LinuxServer `PUID`/`PGID` mechanism.

## 3. Obtain the source

If Git is installed, clone into the empty source directory:

```sh
git clone --branch main https://github.com/CINR-IO/cinr.git "$CINR_DIR/source"
cd "$CINR_DIR/source"
```

Alternatively, download **Code → Download ZIP** from
[the repository](https://github.com/CINR-IO/cinr), extract it, and copy the repository
contents into `$CINR_DIR/source` through the NAS file manager or an SMB share.
Include dotfiles and avoid an extra nested `cinr-main` directory.

Verify the checkout:

```sh
cd "$CINR_DIR/source"
ls Dockerfile compose.nas.yaml frontend/package-lock.json go.sum
```

## 4. Configure the environment

Create the private environment file:

```sh
cp .env.nas.example .env
chmod 600 .env
vi .env
```

Use the text editor of choice. Set a unique password and the TMDB API key:

```dotenv
CINR_PASSWORD=REPLACE_WITH_A_UNIQUE_PASSWORD
CINR_BIND=127.0.0.1
CINR_UID=1000
CINR_GID=1000
TZ=UTC
CINR_SECURE_COOKIE=false
TMDB_API_KEY=REPLACE_WITH_A_TMDB_V3_API_KEY
SONARR_URL=
SONARR_API_KEY=
RADARR_URL=
RADARR_API_KEY=
EMBY_URL=
EMBY_API_KEY=
```

- The administrator password must be 16–72 bytes. The supplied template's password
  is a rejected placeholder. Generate a password, for example with
  `openssl rand -hex 24` when OpenSSL is installed, and store it securely.
- Compose interpolates `.env` values; hexadecimal passwords avoid `$` escaping issues.
- The initial username is `admin`. Its password is hashed into SQLite on first startup.
  Changing `CINR_PASSWORD` afterwards does not reset an existing account.
- Keep optional integration values empty until intentionally configuring them.
- Keep secure cookies disabled for HTTP; enable them when accessing through HTTPS.
- The default bind address is loopback. For direct LAN access, deliberately set
  `CINR_BIND` to the NAS's LAN IP or `0.0.0.0`. The latter listens on all host
  interfaces; apply suitable network access controls. Do not forward the alpha's
  HTTP port directly to the internet.

## 5. Build and start

Run this standalone file by itself; do not merge it with `compose.yaml` or
`compose.dev.yaml`:

```sh
cd "$CINR_DIR/source"
sudo docker compose -p cinr -f compose.nas.yaml config -q
sudo docker compose -p cinr -f compose.nas.yaml up -d --build
sudo docker compose -p cinr -f compose.nas.yaml ps
sudo docker compose -p cinr -f compose.nas.yaml logs --tail=100 cinr
```

The first build downloads dependencies, compiles the frontend, runs backend tests
and builds the Go server. `config -q` checks configuration without printing expanded
secrets. Do not share unrestricted `docker compose config` output.

The example mounts only the adjacent `config`, `media` and `downloads` directories.
It does not automatically attach an existing media stack, library or Docker network.

Check health from the NAS when using the default loopback binding:

```sh
curl -fsS http://127.0.0.1:18080/healthz
```

Expect `ok`. If binding to a particular LAN address instead, use that address in
the health URL. Container health status may take several check intervals to update.

### Open the interface

With the default loopback binding, run this on the computer used to access CINR:

```sh
ssh -N -L 18080:127.0.0.1:18080 USERNAME@nas.example
```

Keep the tunnel open and browse to **http://127.0.0.1:18080**.
With deliberately configured LAN binding, browse to **http://nas.example:18080**,
substituting the NAS's real hostname or IP.

### UGREEN Docker app workflow

For a GUI-managed deployment, use **Docker → Project → Create** and choose a project
name such as `cinr`. Set the working directory to `$CINR_DIR/source` and select
`compose.nas.yaml` where supported, or paste its contents into the YAML editor.
Ensure `.env` values are loaded or enter them using the app's environment controls.

The build context must contain the complete repository. Pasting the Compose file
into an unrelated empty folder cannot build CINR. Use the SSH workflow if the app
cannot configure the build context or environment file. Do not create a second
project if CINR has already been started through SSH.

For existing deployments, retain the established Compose project name, file
selection and bind mounts when adopting updated examples.

## 6. First login and libraries

Sign in as `admin` with the configured password and finish the setup wizard.
A temporary mixed library at `/data` is suitable for completing initial setup.

In **Settings → Libraries**, replace that temporary entry with:

| Name | Container directory | Type |
|---|---|---|
| TV | `/data/tv` | `television` |
| Movies | `/data/movies` | `movies` |

Do not keep `/data` alongside these child roots: overlapping libraries are rejected.
The directories must exist and must not use symlinks. Enter container paths rather
than `$CINR_DIR` host paths.

Create a quality profile in each module before adding media. A simple initial
profile can allow `WEB-DL 1080p` with suitable size limits. Leave upgrades disabled
until desired. Use **Copy** initially under **Settings → Import naming**. Hardlinks
require compatible filesystem and mount arrangements.

Use the header's appearance control for light, dark or system mode.

## 7. Existing test media and manual import

Place copies of authorised media in the evaluation library. In Television or
Movies, choose the root and quality profile, then select **Identify configured root**.
Original files should remain in the established library during evaluation.

For a manual import, place a copy under `$CINR_DIR/downloads`. Example filenames:

```text
Example.Show.S01E01.1080p.WEB-DL.mkv
Example.Movie.2025.1080p.WEB-DL.mkv
```

The actual title must match the catalogue entry. In **Settings → Manual import**,
select the title and enter its container source path, such as
`/downloads/Example.Movie.2025.1080p.WEB-DL.mkv`. Preview before applying.

Imports retain download sources, check actual size limits and verify checksums.
Published names include a release identifier; previous versions are retained.
Ambiguous filenames, multi-episode files and unknown existing qualities may require
review workflows that are not yet complete. See [implementation status](ALPHA_IMPLEMENTATION.md).

## 8. Indexers and Prowlarr

In **Indexers**, create and save an entry, then test its connection:

| Field | Value |
|---|---|
| API endpoint | Complete Newznab/Torznab API endpoint, without query parameters |
| API key | Key for that endpoint |
| Protocol | Usenet for Newznab; Torrent for Torznab |
| Categories | IDs appropriate to the provider; common parent categories are 2000 for movies and 5000 for TV |
| Enabled | Enable only entries intended for CINR searches |

A Prowlarr endpoint may resemble `http://prowlarr.example:9696/1/api`. Copy the
actual per-indexer endpoint; the numeric ID is installation-specific. Enter the
API key separately, not as a URL query. This uses Prowlarr's indexer endpoints and
does not imply native application-sync support.

## 9. Download clients and shared paths

CINR delegates transfers to SABnzbd or qBittorrent. Use isolated client instances
and a dedicated category during evaluation; this guide does not create or
reconfigure existing clients.

| Setting | SABnzbd | qBittorrent |
|---|---|---|
| Example URL | `http://TEST_SAB_HOST:8080` | `http://TEST_QBIT_HOST:8080` |
| Authentication | API key | Web UI username/password |
| Category | Dedicated category, such as `cinr-test` | Dedicated category, such as `cinr-test` |

Use each instance's actual published port. `localhost` inside CINR means the CINR
container. Use a reachable host/published port or a service name on an intentionally
shared Docker network.

A category does not isolate storage. The downloader's completed files must be in
the evaluation downloads directory. For example, a test downloader might mount:

```yaml
volumes:
  - /path/to/persistent/cinr/downloads:/test-downloads
```

CINR's Compose file exposes that same host directory as `/downloads`. If the client
reports `/test-downloads/complete/file.mkv`, configure:

| Mapping | Value |
|---|---|
| Remote download prefix | `/test-downloads` |
| Local download prefix | `/downloads` |

No mapping is needed when both containers already report the same `/downloads`
prefix for the same host files. Path mapping does not transfer files between hosts
or mount remote storage.

Save and test the client connection. CINR polls approximately every 30 seconds and
tracks jobs submitted by CINR, rather than adopting unrelated history. Completed
torrents can continue seeding because sources are retained. **Stop tracking** keeps
the external job and files.

## 10. Optional migration

Set `SONARR_URL`/`SONARR_API_KEY` or `RADARR_URL`/`RADARR_API_KEY` in `.env`, then
apply the changed environment:

```sh
sudo docker compose -p cinr -f compose.nas.yaml up -d
```

Use source base URLs such as `http://SOURCE_HOST:8989` or
`http://SOURCE_HOST:7878`, adjusted for the actual published ports.
In Settings, discover the source, map roots to isolated CINR container roots,
preview conflicts/rule warnings, resolve blocking issues and import the preview.

| Example source root | CINR root |
|---|---|
| `/source-library/tv` | `/data/tv` |
| `/source-library/movies` | `/data/movies` |

Migration discovery uses GET requests; import writes to CINR's database. It does
not copy media payloads or change the source installation. Existing file records
are associated only when accessible in the mapped evaluation paths. Unsupported
compound custom formats and advanced naming tokens are preserved and flagged
rather than silently approximated.

## 11. Optional Emby integration

Use a test Emby server with access only to the evaluation media folder initially.
Set `EMBY_URL` and `EMBY_API_KEY`, then recreate CINR with `up -d`. An example base
URL is `http://TEST_EMBY_HOST:8096`; use the actual port and omit the `/web` UI path.

Configuring Emby enables library-refresh requests after imports. Collection
publishing also writes to that configured server, so choose the instance deliberately.

In Collections, test the connection, choose a region/provider, create the collection
and refresh membership. Preview additions/removals before publishing. Regional
availability comes from TMDB provider data, separately from original networks.
Membership derives from CINR's catalogue; publication manages recorded CINR-owned
Emby collections. Removing collection membership does not delete media files.

## 12. Automatic searches

In **Settings → Automatic missing searches**, choose clients and explicitly enable
acquisition after verifying paths and profiles. The worker runs approximately every
15 minutes and requires monitored titles, episode metadata for TV, enabled indexers
and compatible clients/profiles. Profiles awaiting migration review remain blocked.
A manual cycle can be started from the same section.

## 13. Lifecycle and updates

Run commands from `$CINR_DIR/source`, retaining the same project name and Compose file:

```sh
sudo docker compose -p cinr -f compose.nas.yaml ps
sudo docker compose -p cinr -f compose.nas.yaml logs --tail=200 cinr
sudo docker compose -p cinr -f compose.nas.yaml logs -f cinr
sudo docker compose -p cinr -f compose.nas.yaml restart cinr
sudo docker compose -p cinr -f compose.nas.yaml stop cinr
sudo docker compose -p cinr -f compose.nas.yaml start cinr
```

`restart` does not apply changed environment values. Use `up -d` after `.env` or
Compose changes. `down` removes this project's containers/network but leaves these
bind-mounted directories in place; deleting the directories removes persistent data.
Avoid global pruning commands during routine updates.

Before updating, download a database snapshot through Settings and store a copy
outside the installation tree. Record the current commit and retain the image:

```sh
cd "$CINR_DIR/source"
git rev-parse HEAD
sudo docker image tag cinr:local cinr:before-update
git pull --ff-only origin main
sudo docker compose -p cinr -f compose.nas.yaml config -q
sudo docker compose -p cinr -f compose.nas.yaml up -d --build
sudo docker compose -p cinr -f compose.nas.yaml ps
```

Git commands apply only to cloned installations. For ZIP installations, replace the
complete source checkout while retaining private `.env` and sibling data directories.
Rebuild after replacing source. `docker compose pull` alone does not update this
local-source image. Downgrades may require the matching pre-update database snapshot;
an older image is not guaranteed to support a newer database.

## 14. Backups and restore

Snapshots run after each 24 hours of continuous uptime. Retention is the newest
14 snapshot files, including manual snapshots; this is not a calendar-time schedule.
Create a manual snapshot for an immediate backup.

Snapshots reside at `$CINR_DIR/config/backups`. They contain database state, not
media payloads. Protect `.env` and data separately, and keep configuration snapshots
private because the database can contain integration credentials.

```sh
sudo ls -lh "$CINR_DIR/config/backups"
```

Choose an actual timestamped filename beginning with `cinr-` and ending with `.db`.
The UI download may use `cinr-backup.db`; prefer the original timestamped copy
retained in the backup directory for CLI recovery.

Run restore with CINR stopped:

```sh
sudo docker compose -p cinr -f compose.nas.yaml stop cinr
sudo docker compose -p cinr -f compose.nas.yaml run --rm --no-deps cinr restore cinr-TIMESTAMP.db
```

Replace `cinr-TIMESTAMP.db` with the actual filename. Inspect the result. **Only after
restore reports success**, start the service:

```sh
sudo docker compose -p cinr -f compose.nas.yaml up -d
```

Restore validates integrity/schema, creates a pre-restore snapshot when possible
and revokes sessions. The shared config lock refuses recovery while another CINR
process is using the directory. Never remove SQLite WAL/SHM files manually while
the service runs or copy only the live database as a snapshot substitute.

## 15. Troubleshooting

| Symptom | Action |
|---|---|
| Dockerfile/package files missing | Set the build context to the complete repository root. |
| Lockfile mismatch | Obtain source and lockfiles from the same commit; retain the lockfiles. |
| Cannot assign requested address | Bind only to an address assigned to the host, or use loopback/all-interface binding deliberately. |
| Port already allocated | Choose an unused host port; leave the container target at 8080. |
| Interface inaccessible | Check status/logs, hostname, port, firewall and whether an SSH tunnel is required. |
| Login loops over HTTP | Disable secure cookies for HTTP and recreate with `up -d`. |
| Password unchanged after editing `.env` | Bootstrap settings do not reset an existing administrator hash. |
| Readonly database / permissions | Check the writable config mount, configured UID/GID and UGOS ACLs. |
| Configuration in use | Stop the other process using the same config before recovery. |
| Root rejected | Use existing, non-overlapping container directories under `/data` without symlinks. |
| Metadata unavailable | Check the v3 API key, DNS and outbound HTTPS; recreate after environment changes. |
| Client connection fails | Verify reachable host/published port, credentials and category; avoid container-local `localhost`. |
| Completed file unavailable | Verify that both applications see the same physical file and that prefix mapping is correct. |
| Hardlink fails | Use Copy initially; linking depends on filesystem/mount support. |
| Quality rejected | Check actual file size/runtime, profile order, scoring and unknown existing quality. |
| Migration requires review | Adapt flagged conditions explicitly; preserved originals are not silently enabled. |
| Pending restore state exists | Keep the service stopped and inspect the error before retrying. |

For private HTTPS access, intentionally configure a reverse proxy to the published
CINR port and enable secure cookies. Hostnames, certificates, DNS, firewalls and
reverse proxies are deployment-specific and are not modified by these examples.

## References

- [UGREEN Docker app overview](https://support.ugnas.com/detail/article/en-US/236)
- [UGREEN SSH access](https://support.ugnas.com/detail/article/en-US/481)
- [Docker Compose](https://docs.docker.com/reference/cli/docker/compose/)
- [Compose build configuration](https://docs.docker.com/reference/compose-file/build/)
- [Environment interpolation](https://docs.docker.com/compose/how-tos/environment-variables/variable-interpolation/)
- [Implementation status](ALPHA_IMPLEMENTATION.md)
