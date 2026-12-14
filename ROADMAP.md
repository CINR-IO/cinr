# Roadmap

Delivery priorities, not dates or completion claims. [Features](FEATURES.md)
tracks what works today.

## 1. Films, series and the TV guide

Films and series from a playlist, with resume, and a full guide grid on the TV.

## 2. Samsung TV app on real sets

Install on real TVs from Tizen 5.0 and fix what only hardware shows, above all
playback. Test against live playlists and VPN providers.

## 3. What paid players have and CINR does not

- Catch-up and timeshift where the provider keeps an archive.
- Search and a parental PIN on the TV.
- Audio and subtitle choice.

## 4. Silo plugin

A plugin that shows your CINR channels inside Silo's web app. It links with the
same code as a TV and uses the [TV API](docs/backend.md#tv-api-the-tvs-own-token),
so it gets your edited playlist.

Silo's project [rules out live TV](https://github.com/Silo-Server/silo-server/blob/main/docs/non-goals.md),
plugins included. So this plugin is unofficial: it is not in Silo's catalogue,
Silo does not support it, and it cannot appear in Silo's own TV apps. On a TV,
use the CINR app.

## 5. More TVs

LG, Android TV, Fire TV and Apple TV. Publishing to TV app stores.
