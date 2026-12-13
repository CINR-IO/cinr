# CINR on a NAS

Uses the ready-made image, so nothing is downloaded as source or built on the
NAS. Works with any NAS that runs Docker Compose projects (UGREEN, Synology,
QNAP, Unraid with Compose).

## Install

1. In the NAS Docker app create a Compose project in a folder such as
   `docker/cinr` and paste in
   [compose.nas-image.yaml](../compose.nas-image.yaml).
2. Start the project. There is one container, `cinr`.
3. Open `http://YOUR-NAS-IP:18080` and create your account.
4. Setup then asks what CINR should look after and connects your apps one at a
   time, testing each.

Do step 3 straight away: until the account exists, anyone who can reach the page
can create it. Keep port 18080 on your home network and do not forward it on your
router.

## Use the apps and library you already have

To reach Sonarr, Radarr and the rest by name (`http://sonarr:8989`), put CINR on
their Docker network. Add this to the `cinr` service and to the end of the file,
using your network's name:

```yaml
    networks: [default, arr]

networks:
  arr:
    external: true
    name: media-stack-network
```

To use your library, change `./media` to its folder, for example
`/volume3/data/media:/data:ro`. `ro` means CINR can look but not change
anything; remove it if CINR should import and rename files. CINR does not change
the ownership of a folder that has files in it, so set `PUID` and `PGID` to the
owner of your media.

## Settings and series and films

All settings are in [installing](INSTALL.md#settings). To manage series and films
inside CINR, see [series and films](MANAGER.md).

## Update

Pull the new image in the NAS Docker app and recreate the project. Download a
database backup first from **Settings > Backup**.

## If it will not start

| What you see | Fix |
|---|---|
| `permission denied` in the log | Set `PUID` and `PGID` to the user that owns the folders |
| Image cannot be pulled | The image is not public yet, or the NAS is offline |
| An app does not answer | Check CINR is on the app's Docker network, or use the NAS address and the app's port |
