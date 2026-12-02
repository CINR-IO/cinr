# Isolated NAS development deployment

CINR remains an alpha under development. Use a separate directory such as
`/volume2/docker/cinr-dev`; do not replace the existing media stack.

Copy `.env.example` to `.env`, set a unique `CINR_PASSWORD` (16–72 bytes), and
supply a TMDB API key. Run:

```sh
docker compose -p cinr-dev -f compose.yaml -f compose.dev.yaml up -d --build
```

The override uses independent named media, download and configuration volumes.
It does not mount any production paths. The default service binds to localhost
port 18080; use an SSH tunnel for access or deliberately set CINR_BIND to a LAN
address in `.env`. Use HTTPS and CINR_SECURE_COOKIE=true behind a proxy.

1. Complete setup, create `/data` library roots and add quality profiles.
2. Use isolated SABnzbd/qBittorrent instances with a dedicated `cinr` category.
3. Map their remote completed-download prefix to CINR's `/downloads` mount.
4. Add Newznab/Torznab API endpoints (Prowlarr endpoints are supported).
5. Search/add a title, search releases, and submit an eligible release.
6. The queue reconciles every 30 seconds, copies completed media, verifies its
   checksum, records the import, then requests an Emby refresh if configured.
7. Enable automatic missing searches explicitly in Settings when desired.

Do not point development at existing Sonarr, Radarr or Emby services without a
separate intentional configuration decision. Migration source APIs are read-only;
Emby publication and refresh APIs write to the configured Emby instance.

Native downloads are delegated to external clients. Never run restore while the
service is running. See the implementation checklist for remaining limitations.
