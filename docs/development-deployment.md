# Isolated development deployment

Use a dedicated checkout and Compose project for development. Do not attach
established library directories or replace an existing media stack.

Copy `.env.example` to `.env`, set a unique administrator password of 16–72 bytes
and configure a TMDB v3 API key. From the repository root:

```sh
docker compose -p cinr-test -f compose.yaml -f compose.dev.yaml config -q
docker compose -p cinr-test -f compose.yaml -f compose.dev.yaml up -d --build
```

The override uses independent named media, download and configuration volumes.
The default service binds to loopback port 18080. For remote access, use an SSH tunnel
or deliberately configure a host LAN interface. Use secure cookies only with HTTPS.

1. Complete setup and configure existing container roots under `/data`.
2. Create profiles and use only copies of authorised test media.
3. Configure isolated downloader instances and a dedicated category.
4. Map their completed files to the same storage exposed under `/downloads`.
5. Configure Newznab/Torznab endpoints and test connections.
6. Search/add media, review releases and exercise imports before enabling automation.
7. Use a test Emby instance when evaluating refresh/publication writes.

Keep the same project/file flags for lifecycle commands. Named volumes persist
across ordinary container recreation; `down -v` removes them and is not an update step.

For persistent bind mounts and NAS-specific setup, see [the installation guide](UGREEN_INSTALL.md).
Migration discovery is read-only, while imports write to CINR storage and Emby
integration can write to its configured server. Review [current limitations](ALPHA_IMPLEMENTATION.md).
