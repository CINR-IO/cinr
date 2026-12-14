# CINR on Coolify

No server folders, passwords or keys to create. `compose.coolify.yaml` handles them.

## Deploy

1. In Coolify select **+ New** and choose this repository.
2. Set the branch to `main`, **Build strategy** to **Compose** and
   **Docker Compose Location** to `/compose.coolify.yaml`.
3. Select **Deploy**. The first build takes several minutes.
4. Open the address Coolify shows. To use your own domain, add it under
   **Domains** for service `cinr`, port `8080`.
5. Sign in as `admin`. The password is `SERVICE_PASSWORD_CINR` under
   **Environment Variables**.

## Try it

Add an **M3U link** playlist with this address. Nine entries should appear as
five channels.

`https://raw.githubusercontent.com/CINR-IO/cinr/main/docs/samples/test-playlist.m3u`

A TV has to reach this server, so give it a domain with HTTPS if the TV is not on
the same network.
