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
4. Add your playlist, then open CINR on your TV and link it.

Do step 3 straight away: until the account exists, anyone who can reach the page
can create it. Keep port 18080 on your home network and do not forward it on your
router.

CINR needs no media folders and no connection to other containers. All settings
are in [installing](INSTALL.md#settings).

## Update

Pull the new image in the NAS Docker app and recreate the project. Download a
database backup first from **Settings > Backup**.

## If it will not start

| What you see | Fix |
|---|---|
| `permission denied` in the log | Set `PUID` and `PGID` to the user that owns the config folder |
| Image cannot be pulled | The NAS is offline, or cannot reach `ghcr.io` |
