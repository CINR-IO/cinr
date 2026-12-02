# Alpha implementation state

Baseline: 725627241d834256142155257ecc93561b1c316d, inspected 2026-12-02.
This is an execution checklist, not a claim of alpha readiness.

## Audit

- Baseline GitHub CI run 46881786380 succeeded (Go tests/race/vet and Docker).
- No AGENTS.md exists in the baseline repository tree.
- Independent titles/profiles exist; file scans do not populate titles.
- Migration is read-only discovery only; indexer/download screens are placeholders.
- Collections currently derive membership from Emby and publish add-only changes.
- React package has no tests or lockfile. Go checksum file is absent.
- Local execution: GitHub DNS unavailable, Go absent, Docker daemon unavailable,
  npm offline cache incomplete. Use connected GitHub API and CI for validation.

## Current implementation sequence

- [x] Inspect source, documentation and recent commit history.
- [x] Add modular release parser and profile decision engine, with tests.
- [x] Add Newznab/Torznab search adapter, category mapping and mock tests.
- [x] Add SABnzbd/qBittorrent adapters and mock tests.
- [x] Add isolated no-overwrite copy/hardlink/move importer and safety tests.
- [x] Verify adapter packages with Go tests/race/vet and Docker CI (run 46891006400).
- [x] Connect adapters to persisted configuration, search and queue APIs/UI.
- [ ] Verify acquisition API/UI and isolated end-to-end import fixture in CI.
- [ ] Queue reconciliation, remote mappings, completed download automatic import.
- [ ] Durable dispatch/import recovery and failed-release blocklist.
- [ ] Existing-file identification into independent titles, matching review UI.
- [ ] Persistent seasons/episodes, monitoring, missing detection and calendar.
- [ ] Metadata cache, refresh scheduling, artwork and offline details.
- [ ] Full profile editor: ordered groups, definitions, custom formats, assignment.
- [ ] Migration preview/conflict decisions and validated transactional import.
- [ ] Catalogue-based regional collections with explicit publishing preview.
- [ ] Authentication integration tests, persistent restart tests and restore checks.
- [ ] Frontend tests, dependency locks and AMD64/ARM64 Docker verification.
- [ ] Complete end-to-end isolated acceptance test; document limitations.

## Safety constraints

Do not connect to the NAS or existing services while developing. Use mock HTTP
servers and temporary media. Importer never replaces a destination; copying is
published using a temporary file and exclusive hardlink. Hardlinks require one
filesystem. Move removes the source only after successful publication and a
source identity/size/time recheck. Configured import directories must be trusted:
concurrent hostile filesystem mutations are outside this alpha's threat model.
