# Alpha implementation status

CINR is under alpha development. The functional alpha and production readiness have
not been declared complete. This document distinguishes implemented workflows from
remaining acceptance work.

## Implemented

- Independent SQLite title catalogue with multiple roots and quality profiles.
- TMDB search/add, cached metadata/artwork/cast, episodes and scheduled metadata refresh.
- Conservative existing-file identification, monitoring, missing-media views and calendar.
- Ordered/grouped quality policies, cutoffs, regex format scoring and size definitions.
- Newznab/Torznab adapters, categories, connection tests and interactive release decisions.
- Optional use of Prowlarr's per-indexer API endpoints.
- Stored client/indexer settings with credentials omitted from read responses.
- Opt-in scheduled missing searches, SABnzbd/qBittorrent submission and reconciliation.
- Persistent queue state, per-media duplicate guards and failed-release blocking.
- Remote prefix mapping, completed-download imports and manual import previews.
- Exclusive publication, checksum journal recovery and retained source/previous-version files.
- Unknown existing qualities require review; import size limits use actual file bytes.
- Read-only Arr discovery, stored previews, root mapping and transactional import.
- Supported profile, tag, size-definition, naming and custom-format migration.
- Original source settings retained when unsupported conditions require review.
- Source episode monitoring, file associations and Sonarr identifier resolution.
- Catalogue-based regional provider collections and explicit Emby publishing previews.
- Ownership checks restricting publication to recorded CINR-managed collections.
- Setup, administrator/viewer roles, health checks and audit history.
- Automated/manual snapshots and offline restore protected by a configuration lock.
- Isolated Docker examples, dependency locks and responsive appearance modes.

## Verification

[GitHub Actions](https://github.com/CINR-IO/cinr/actions) is the authoritative source
for results against a particular commit. The verification suite covers:

- Go compilation, race tests, vet and formatting.
- Dependency-lock consistency and frontend compilation/tests.
- Indexer and downloader protocols using mock services.
- Temporary-directory import safety, actual size policies and retained media versions.
- Source migration fixtures and transactional rollback.
- An isolated migration → metadata → search → download → import → Emby publication workflow.
- Database reopen/restart persistence, roles, snapshot integrity and offline recovery.
- Setup/configuration/catalogue browser workflows and responsive overflow checks.
- Linux AMD64/ARM64 Docker builds.

Mock and container coverage does not establish compatibility with every external
service version or storage filesystem. Check the relevant CI revision and deployment
requirements when evaluating a release.

## Remaining acceptance work

- [ ] Explicit matching UI for ambiguous filenames and multi-episode/season-pack mapping.
- [ ] Broader translation of compound Arr custom-format conditions and advanced naming tokens.
- [ ] Explicit file/version selection for missing or inaccessible previously indexed files.
- [ ] Browser coverage for those review workflows as they are implemented.

Unsupported cases currently reject or require review rather than silently replacing
media or approximating source rules. Compatibility checks against additional isolated
service versions are a continuing validation activity.

## Contribution guidance

Inspect the current implementation and CI before extending a module. Protocol/policy
packages live in `internal/quality`, `internal/indexer`, `internal/download` and
`internal/mediafs`; corresponding root Go modules provide persistence and HTTP workflows.
Preserve the Cinema & Cobalt design and document behavioural changes.

Import directories must be trusted; hostile concurrent filesystem mutations are
outside the current threat model. Automated imports retain download sources and old
versions. Retained versions may appear separately in a media server; cleanup is not
automatic. Hardlinks depend on filesystem and mount support.
