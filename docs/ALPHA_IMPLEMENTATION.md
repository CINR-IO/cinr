# Alpha implementation state

Baseline: 725627241d834256142155257ecc93561b1c316d; audited 2026-12-02.
The functional alpha has not been declared ready. Keep this checklist current.

## Implemented

- Independent SQLite title catalogue, multiple configured roots and profiles.
- TMDB search/add, cached details/cast/images, persistent episodes and metadata refresh.
- Conservative existing-file identification with exact-match disambiguation.
- Title/episode monitoring, missing episode detection, calendar and poster library sorting.
- Ordered/grouped quality decisions, cutoffs, regex custom scoring and size definitions.
- Newznab/Torznab search, categories, connection tests and optional Prowlarr API endpoints.
- Stored indexer/client configuration; secrets hidden in read responses and from viewers.
- Interactive release search/scoring/rejection reasons and opt-in scheduled missing search.
- SABnzbd and qBittorrent submission/progress/completion adapters with mock tests.
- Durable dispatch, uncertain submission recovery, per-media duplicate guards and blocklist.
- Remote path mapping with directory-boundary checks; automatic completed-download imports.
- Copy/hardlink imports, exclusive atomic publication, durable checksum journal and recovery.
- Versioned upgrades preserve previous files and record them without deleting or replacing them.
- Existing media with unknown quality requires explicit review; import size policy uses actual bytes.
- Naming settings, manual import previews and source change validation.
- Read-only Arr discovery, stored migration previews, root mapping and conflict skipping.
- Transactional migration of titles/profiles/tags/size definitions and supported custom formats/naming.
- Original source settings are also preserved losslessly in migration snapshots.
- Unsupported source profile conditions are blocked from acquisition pending explicit review.
- Sonarr TVDB-to-TMDB identifier resolution; source season preferences retained during refresh.
- Regional provider availability from TMDB, independent of original TV networks and Emby.
- Catalogue-based collections, owned Emby collection checks and explicit publishing previews.
- Authentication/admin/viewer boundary, setup, activity/audit records and DB-aware health check.
- Automatic backups and offline restore protected by an exclusive config-volume lock.
- Isolated development Compose override with independent named data/download volumes.
- Go/checksum and npm lockfiles; frontend logic/render tests; container acceptance smoke test.

## Verification evidence

- Baseline CI 46881786380: success.
- Adapter CI 46891006400: Go race/vet and Docker passed.
- Catalogue/migration/collection CI 46893214747: Go tests/race/vet/build,
  frontend tests/TypeScript build, AMD64+ARM64 Docker builds passed.
- Import journal/upgrade CI 46893953788: all checks passed.
- Container acceptance CI 46894667809: all checks passed, including login/roles, restart,
  backup integrity, rejected online restore, successful offline restore and both architectures.
- Full source-episode, acquisition, collection and restart fixture: passed in CI.
- Final verified code: `ce0cf97e7dae5feffd4165df884cf0dcb679fe51`.
- [CI 46899761676](https://github.com/CINR-IO/cinr/actions/runs/46899761676):
  all strict Go/frontend/container/browser checks and both architectures passed.
  Browser checks cover setup, profiles, indexers, episode controls and overflow at
  desktop/tablet/mobile sizes.
- Local Node tests pass. Local Go is absent, Docker daemon unavailable and GitHub DNS
  blocked, so Go/container verification uses the connected GitHub CI runner.
- No production NAS, existing service or real media library has been accessed.

## Remaining acceptance work

- [x] Confirm implementation commits pass all CI, including container smoke and both architectures.
- [x] Confirm strict CI after formatting, dependency locks and final import safety fixes.
- [x] Commit generated gofmt output, tidy go.mod and patched Vite lockfile; enforce consistency.
- [x] Verify source episode monitoring and read-only existing file associations with fixtures.
- [ ] Add explicit matching UI for ambiguous filenames and multi-episode/season-pack mapping.
      These cases currently reject safely; files are retained.
- [ ] Expand translation of compound Arr custom-format conditions and advanced naming tokens.
      Unsupported rules are preserved and flagged for manual review, never silently enabled.
- [ ] Add an explicit file/version selection workflow for missing/inaccessible previously indexed files.
- Optional later compatibility validation: real isolated provider/client installations. Current
  integration evidence deliberately uses controlled mocks and leaves production untouched.
- [x] Exercise setup/configuration/catalogue browser interactions and responsive overflow checks.
- [ ] Extend browser coverage to explicit ambiguous-file matching once that workflow exists.
- [x] Complete the isolated mock acceptance run across migration, metadata, indexer search,
      download submission, completed import, Emby refresh, collection publication and DB reopen.

## Resume precisely

Inspect `git log` and the latest CI first. Fix any failing checks before extending scope.
New packages are `internal/quality`, `internal/indexer`, `internal/download`, and
`internal/mediafs`; HTTP wiring and SQLite services live in the corresponding root Go files.
Do not restart or rewrite the project. Preserve the Cinema & Cobalt design.

Directories used by imports must be trusted: hostile concurrent filesystem mutations
are outside this alpha's threat model. Hardlinks require one filesystem. Automated
imports default to copying and retain download sources. Old media versions are retained
on disk and may appear as additional versions in a media server; cleanup is not automatic.
