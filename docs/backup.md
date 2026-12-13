# Backup and restore

CINR creates a snapshot after each 24 hours of continuous uptime and supports
manual snapshots from Settings. Retention is the newest 14 snapshot files,
including manually created ones. Create a manual snapshot for immediate protection.

Snapshots reside under `/config/backups` inside the container. Host locations depend
on the deployment's config mount. Keep independent private copies outside that
storage. Snapshots contain database state, not media files, and can contain service
credentials. Stored credentials are encrypted with `CINR_SECRET_KEY` or
`/config/secret.key`, which snapshots do not include: keep a copy of it. Protect
`.env` and media/download data separately.

## Offline restore

Use the same Compose project, file selection and storage mounts as the running
deployment. This example uses `compose.nas.yaml`; with the ready-made image use
`compose.nas-image.yaml`:

```sh
docker compose -p cinr -f compose.nas.yaml stop cinr
docker compose -p cinr -f compose.nas.yaml run --rm --no-deps cinr restore cinr-TIMESTAMP.db
```

Replace the filename with an existing timestamped backup in `/config/backups`.
Inspect the result. Start the service only after restore reports success:

```sh
docker compose -p cinr -f compose.nas.yaml up -d
```

Restore validates integrity/schema, creates a pre-restore snapshot when possible
and signs out every restored session, app token and TV. The configuration lock rejects concurrent use.
Test recovery on isolated storage. Do not remove WAL/SHM files while CINR runs or
copy only the live database as a substitute for a snapshot.

See [installing](INSTALL.md) for folders and permissions.
