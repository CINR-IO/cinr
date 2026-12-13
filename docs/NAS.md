# CINR on a NAS

Uses the ready-made image, so nothing is downloaded as source or built on the
NAS. Works with any NAS that runs Docker Compose projects (UGREEN, Synology,
QNAP, Unraid with Compose).

## Install

1. In your NAS file manager make a folder such as `docker/cinr`, and inside it
   three empty folders: `config`, `media` and `downloads`.
2. In the NAS Docker app create a Compose project in `docker/cinr` and paste in
   [compose.nas-image.yaml](../compose.nas-image.yaml).
3. Replace `${CINR_PASSWORD:-}` with a password of 16 to 72 characters. Avoid
   the `$` character.
4. Start the project. The `folders` service runs once and then stops; that is
   expected.
5. Open `http://YOUR-NAS-IP:18080` and sign in as `admin`.

Keep port 18080 on your home network. Do not forward it on your router.

## Use a library you already have

Change `./media` in the file to your library folder, in both places it is used.
CINR never changes the ownership of a folder that has files in it, so run it as a
user who can already write there: set `CINR_UID` and `CINR_GID`.

## Update

Pull the new image in the NAS Docker app and recreate the project. Download a
database backup first from **Settings > Backup**.

## If it will not start

| Log message | Fix |
|---|---|
| `set unique CINR_PASSWORD` | The password is missing or shorter than 16 characters |
| `permission denied` | The folder has files owned by another user; set `CINR_UID` and `CINR_GID` |
| Image cannot be pulled | The image is not public yet, or the NAS is offline |
