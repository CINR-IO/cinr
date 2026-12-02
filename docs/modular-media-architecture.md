# Modular media architecture and delivery order
Television and Movies are the initial scope, with Sonarr/Radarr functional parity as acceptance criteria. Music, Comics, Books and Audiobooks follow only after the shared foundation is stable. This is an architectural requirement, not a claim of implementation.
## Boundaries
Core owns authentication, persistence, jobs, events, settings, filesystem access and migrations. Media modules own their domain entities, metadata adapters, naming, monitoring and acquisition rules. Shared services own indexers, downloads, processing, storage and collections. Playback adapters (Emby first, then Jellyfin/Plex) are optional and never the catalogue source of truth.
The extension design calls for module-owned routes, capabilities, migrations, jobs and navigation. Future enable/disable controls should stop module-specific jobs without deleting stored data. Versioned interfaces and module-scoped settings should prevent coupling. Start as a modular monolith, not mandatory microservices.
## First milestone
Independent folder import, durable media identities and metadata matching; series/seasons/episodes and movies/editions; unmatched import review; monitoring, calendar, quality profiles, size limits, custom formats, indexer search, download integration, completed import, hardlinks, naming, upgrades, history, exclusions and safe recycle bin. All writes opt-in on isolated test libraries. Collections derive membership from CINR catalogue and map external IDs to Emby only at publication.
## Later modules
Music (artists/albums/tracks), Comics (series/volumes/issues), Books (authors/works/editions), Audiobooks (narrators/chapters). Reuse shared services without forcing TV/movie schemas on other domains.

