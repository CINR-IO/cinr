# Features

CINR is in alpha. This is the one list of what works and what does not. Full
Sonarr and Radarr parity and production readiness are not claimed.

## Series and films

- Own catalogue with TMDB search, artwork, cast, seasons and episodes, and
  scheduled metadata refresh.
- Multiple library folders, identification of existing files, monitoring, wanted
  list, library health scan and calendar.
- A Files page to match, unmatch or delete files, and per-title renaming.
- Quality profiles, ordering and groups, cutoffs, size limits and regex format
  scoring.
- Newznab and Torznab searches, including Prowlarr's per-indexer endpoints, with
  the reason each release was rejected. A release can also be picked by hand.
- Downloads through SABnzbd, NZBGet, qBittorrent, Transmission or Deluge, with a
  persistent queue, duplicate guards, failed-release blocking and path mapping.
- Completed and manual imports with checksum recovery. Download sources and
  earlier versions are kept.
- Migration from Sonarr and Radarr: read-only discovery, preview and
  transactional import of profiles, tags, sizes, naming and custom formats.
- Regional streaming collections, previewed and published to Emby.

## Connected apps

- Sonarr and Radarr used from CINR, with season and episode pages.
- A dashboard and queues for download clients, players, comics, audiobook and
  management apps.

## Live TV

- M3U and Xtream playlists, refreshed every 12 hours.
- FHD, HD, SD and 4K streams merged into one channel, with a channel editor.
- TV guide from XMLTV or the provider.
- TV pairing by QR code or short code, and the API a TV app uses.
- WireGuard VPN per playlist.
- A first Samsung TV app, built from source: pairing, channels, guide and
  playback. Not yet tried on a real TV.

## Platform

- Setup wizard, administrator, viewer and customer accounts, and an activity log.
- Daily and manual database snapshots, with offline restore.
- Web app for phone and desktop in light, dark or system appearance.
- Linux AMD64 and ARM64 images.

## Not done yet

- [ ] Files or releases that hold several episodes.
- [ ] Translation of compound Arr custom formats and advanced naming tokens.
- [ ] Testing the Samsung app on real sets, and media servers and films in it.
- [ ] TV apps for LG, Android TV, Fire TV and Apple TV.
- [ ] A cinr.io website.
- [ ] Running comics, audiobooks, music or books inside CINR.
- [ ] OpenVPN.

Unsupported cases are rejected or held for review. CINR never guesses that an
unrecognised file is safe to delete.

## How much is verified

[GitHub Actions](https://github.com/CINR-IO/cinr/actions) runs formatting, vet,
race tests, dependency locks, service and filesystem fixtures, container
recovery, browser tests and AMD64 and ARM64 builds. It uses stand-ins for other
apps and services: they have not all been run against live installs, providers
or TVs. Import folders must be trusted; hostile changes to files while CINR works
on them are not defended against.
