# VPN for live TV

Send a playlist, its TV guide and its streams through your own VPN. Samsung and
LG TVs need nothing installed: they play from CINR, and CINR goes through the
VPN. Everything else CINR does, such as talking to Sonarr, stays direct.

WireGuard runs inside CINR, so there is no extra container, no `NET_ADMIN` and
no change to your compose file.

## Set it up

1. In CINR, open **Settings > Modules** and set **VPN for live TV** to on.
2. In your VPN provider's account, create a WireGuard configuration for each
   location you want and download the `.conf` files.
3. Open **Live TV > VPN**, upload the files and name them.
4. Press **Test**. It shows the address and country your provider will see. The
   test asks `www.cloudflare.com` for that address, through the VPN.
5. On a playlist, set **Connection** to a location.
6. Reload channels on your TVs.

## Good to know

- If the VPN cannot be reached, loading and playing stop. CINR never falls back
  to your home connection.
- Only administrators can add locations and choose them for a playlist.
- All video for that playlist passes through the CINR server. A TV away from
  home is limited by your upload speed and must be able to reach CINR.
- The files hold private keys. They are encrypted in the database with the key
  in `/config/secret.key`, so keep that file and your backups private.
- Commands in a file, such as `PostUp`, are never run.
- OpenVPN files are not supported.
- A VPN does not change what you are allowed to watch.

## Problems

- **Test fails:** create a fresh file. Providers can retire a server or a key.
- **"This file only sends some traffic through the VPN":** its `AllowedIPs` must
  include `0.0.0.0/0`.
- **One location works on one device only:** many providers allow one connection
  per file, so do not use the same file on another device at the same time.
