# CINR

Read `PRODUCT.md`, `ARCHITECTURE.md` and `DEVELOPMENT.md` first.

## What CINR is

CINR is a base for migrating arr stacks into one manager. Migration from Sonarr and Radarr, the
catalogue and acquisition are that manager's job. TV pairing, playlists and source logins join it
as a module, following `docs/modular-media-architecture.md`, so each side can be switched off.

## TV app direction

- One TV app for live TV and media servers, with the Auger/Silo look, licensed AGPL-3.0.
- Setups: Cinr live TV + Silo; Cinr live TV + Jellyfin or Emby; Silo only.
- CINR's catalogue and automation are an optional layer the TV app can switch on.
- Build on this Go, SQLite and React codebase. Do not add a second backend.
- No hosted account is required. A cinr.io service, if offered, is optional.
- Samsung first, including Tizen 5.0. Then LG, Android TV, Fire TV and Apple TV.
- Recommended: keep indexer and download features in the web app, out of the TV app, to reduce
  app store review risk.
- The owner moved the Samsung app ahead of the TV/movie alpha on 13 December 2026. `ROADMAP.md`
  has the order. Confirm with the owner before starting another platform's app.

## Experts

Agents are in `.claude/agents`, skills in `.claude/skills`. Third-party TV skills are installed by
`scripts/install-tv-skills.sh`.
