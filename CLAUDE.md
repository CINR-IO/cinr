# CINR

Read `PRODUCT.md`, `ARCHITECTURE.md` and `DEVELOPMENT.md` first.

## What CINR is

CINR is an open-source, self-hosted IPTV player: playlists, channel editing, TV guide, TV pairing
and a VPN per playlist, with a TV app. It plays what a playlist holds: live TV, and films and series.
The owner requires films, series and the TV guide. The owner removed the Sonarr/Radarr, download
and file library manager on 14 December 2026; do not bring it back. That version is at the
`last-manager` tag.

## TV app direction

- One CINR TV app, showing what a CINR server offers, with the Auger/Silo look, AGPL-3.0.
- A Silo plugin shows the same edited playlist in Silo's web app, linked by code. Silo rules out
  live TV, so the plugin is unofficial and web only.
- No paid blockers, ever. No hosted account is required.
- Build on this Go, SQLite and React codebase. Do not add a second backend.
- Samsung first, including Tizen 5.0. Then LG, Android TV, Fire TV and Apple TV.
- `ROADMAP.md` has the order. Confirm with the owner before starting another platform's app.

## Experts

Agents are in `.claude/agents`, skills in `.claude/skills`. Third-party TV skills are installed by
`scripts/install-tv-skills.sh`.
