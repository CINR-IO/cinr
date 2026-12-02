# Docker installation

CINR runs as a single container with an embedded web interface and persistent
SQLite storage. The current distribution is built from source; these instructions
do not assume a published image is available.

## Requirements

- Docker Engine with Docker Compose v2 and build support.
- A Linux Docker host or Docker-capable NAS with AMD64 or ARM64 architecture.
- Internet access during image builds and for metadata/indexer services in use.
- A TMDB v3 API key for metadata searches.
- Separate evaluation storage while CINR remains under development.

## Choose a storage layout

| Configuration | Storage | Use |
|---|---|---|
| `compose.yaml` | Read-only sample media and a named config volume | Initial read-only inspection |
| `compose.yaml` + `compose.dev.yaml` | Isolated named config, media and download volumes | Development workflows with writable test storage |
| `compose.nas.yaml` | Bind mounts in directories adjacent to the source checkout | Persistent Linux/NAS evaluation |

Use `compose.nas.yaml` by itself. It is not an override for the other files.

## Quick start with isolated named volumes

```sh
git clone https://github.com/CINR-IO/cinr.git
cd cinr
cp .env.example .env
chmod 600 .env
```

Edit `.env`. Replace the administrator password placeholder with a unique password
of 16–72 bytes and set `TMDB_API_KEY`. Leave optional integration credentials empty
until those services are intentionally configured.

```sh
docker compose -p cinr-test -f compose.yaml -f compose.dev.yaml config -q
docker compose -p cinr-test -f compose.yaml -f compose.dev.yaml up -d --build
docker compose -p cinr-test -f compose.yaml -f compose.dev.yaml ps
```

The default bind address is loopback. Open **http://127.0.0.1:18080** on the Docker
host, or forward that port over SSH from a remote host:

```sh
ssh -N -L 18080:127.0.0.1:18080 USERNAME@docker.example
```

Replace `USERNAME` and `docker.example` with the account and hostname of the Docker
host. Example hostnames in this documentation are placeholders, not services
provided by CINR.

Sign in as `admin` using the configured password and complete setup. Create a
quality profile before adding media. The mixed root `/data` can be used initially;
create separate existing subdirectories before configuring multiple roots.

For bind-mounted libraries, downloader path examples, a NAS app deployment and
full operational commands, follow the [NAS installation guide](UGREEN_INSTALL.md).
Its folder layout also applies to other Linux hosts; vendor-specific UGOS steps
can be omitted.

## Configuration and persistence

`CINR_BIND` controls the published host interface. Keep `127.0.0.1` for SSH-tunnel or
host-local access. For direct LAN access, deliberately select a host LAN IP or
`0.0.0.0` and apply appropriate network access controls. Use secure cookies only
when accessing CINR over HTTPS.

The initial password is stored as a database hash. Changing `CINR_PASSWORD` after
initialisation does not reset the administrator account.

Keep the same Compose project name, file selection and storage mounts for lifecycle
commands. For example, stopping the named-volume deployment above uses:

```sh
docker compose -p cinr-test -f compose.yaml -f compose.dev.yaml stop cinr
```

Do not use `down -v` when preserving named-volume data. Refer to
[backup and restore](backup.md) before upgrades or recovery.
