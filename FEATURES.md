# Features and scope

CINR is under alpha development. Implemented features have automated coverage,
but full Sonarr/Radarr parity and production readiness are not asserted.

## Implemented workflows

- Independent TV/movie catalogue, TMDB metadata, posters and episode records.
- Multiple library roots, monitoring, missing-media views and a calendar.
- Quality profiles, ordering/groups, cutoffs, size policies and regex format scoring.
- Newznab/Torznab searches, categories, connection tests and release rejection reasons.
- SABnzbd/qBittorrent adapters, persistent queue/history, failed-release blocking and path mapping.
- Completed and manual imports with checksum recovery, source retention and versioned upgrades.
- Read-only Sonarr/Radarr discovery and transactional imports of supported settings.
- Catalogue-based regional streaming collections and previewed CINR-owned Emby publication.
- Setup, administrator/viewer roles, audit history, snapshots and offline restore.
- Responsive light/dark/system interface and Linux AMD64/ARM64 Docker builds.

## Remaining alpha work

Ambiguous-file and multi-episode/season-pack mapping, compound migration conditions,
advanced naming translation and explicit file/version review remain incomplete.
See [the detailed checklist](docs/ALPHA_IMPLEMENTATION.md).

## Deferred modules

Native Usenet/BitTorrent engines, music, comics, books/audiobooks, advanced
transcoding, native streaming and playback clients follow the functional TV/movie
alpha. Additional download and media-server adapters are extension goals, not
currently supported integrations.

CINR does not infer that an unrecognised file is safe to delete.
