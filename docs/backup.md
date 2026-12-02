# Backup and restore
Daily snapshots during continuous uptime and manual downloads are supported. Retention is 14 snapshots. Keep independent copies outside the NAS. Restore only with the service stopped:

```sh
docker compose stop cinr
docker compose run --rm --no-deps cinr restore cinr-TIMESTAMP.db
docker compose up -d cinr
```

The restore command checks integrity and schema, creates a pre-restore snapshot, revokes restored account sessions and replaces the database. Never run it against a live instance. Test restoration on an isolated volume first.
