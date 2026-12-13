# Coolify: quickest way to test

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

- **Setup:** choose **Run in CINR**, then pick `/data/tv` and `/data/movies`.
- **Films and series:** paste a TMDB v3 API key when asked, then add a title.
- **Live TV:** add an **M3U link** playlist with this address. Nine entries
  should appear as five channels.

  `https://raw.githubusercontent.com/CINR-IO/cinr/main/docs/samples/test-playlist.m3u`

Searching and downloading also need your own indexer and download client.

## Moving past testing

This install keeps media and downloads in Docker volumes that CINR alone uses.
To work with a real library and download client, mount the same host folders
into both, as described for `compose.nas.yaml` in [INSTALL.md](INSTALL.md#build-from-source).
