# Module rules

How new areas join CINR. The switches that exist today are listed in
[the backend guide](backend.md#modules).

- Core owns accounts, storage, jobs, settings and filesystem access.
- A module owns its records, metadata, naming, monitoring and acquisition rules,
  routes and navigation.
- Indexers, download clients, processing and collections are shared services.
- Playback adapters are optional and never the catalogue's source of truth.
- Switching a module off stops its work and keeps its data.
- Stay one process. Do not require microservices or a second backend.
- File writes are opt-in. CINR never deletes a file unless a person asks it to.

## Order

TV and films come first, with Sonarr and Radarr parity as the goal. Comics and
audiobooks can already be connected to their own apps. Running them, music or
books inside CINR follows a stable TV and film alpha, reusing the shared
services without forcing TV and film records on them.
