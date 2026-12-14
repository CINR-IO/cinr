# Features

CINR is in alpha. This is the one list of what works and what does not.

## Works

- M3U and Xtream playlists, refreshed every 12 hours.
- FHD, HD, SD and 4K streams merged into one channel.
- Channel editor: rename, number, hide, favourite, merge, split, and matching to
  the guide.
- TV guide from XMLTV or the provider.
- Films and series from a playlist, with episodes grouped into seasons and the
  place you stopped remembered.
- TV pairing by QR code or short code, with the API a TV app uses.
- WireGuard VPN per playlist.
- A first Samsung TV app, built from source: pairing, channels, a guide grid,
  films and series with posters and search, and playback with pause and skip.
  Not yet tried on a real TV.
- Administrator and user accounts, and an activity log.
- Daily and manual database snapshots, with offline restore.
- Web app for phone and desktop in light, dark or system appearance.
- Linux AMD64 and ARM64 images.

## Not done yet

- [ ] Testing the Samsung app on real sets.
- [ ] Catch-up and timeshift.
- [ ] Search for live channels and a parental PIN on the TV.
- [ ] Choosing audio and subtitle tracks.
- [ ] TV apps for LG, Android TV, Fire TV and Apple TV.
- [ ] The Silo plugin.
- [ ] OpenVPN.

## How much is verified

[GitHub Actions](https://github.com/CINR-IO/cinr/actions) runs formatting, vet,
race tests, dependency locks, container recovery, browser tests, the TV app's
tests and AMD64 and ARM64 builds. It uses stand-ins for providers: these have not
all been tried against live services or TVs.
