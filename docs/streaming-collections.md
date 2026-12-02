# Streaming Collections
Status: planned; not yet implemented.
CINR owns provider identities, region-specific availability and original network/studio associations separately. TMDB watch-provider data (with required JustWatch attribution) supplies regional availability; network and production metadata supply original-brand associations. Never infer availability from original network. Default region configurable per installation (GB for initial UK deployment).
## Discovery and library
Browse provider tiles, filter movies/TV, owned/unowned, availability type (subscription by default), original network vs current availability. Allow overlapping collections, custom names/artwork, exclusions and manual overrides. Discovery does not initiate acquisition without user approval.
## Synchronisation
Canonical CINR collection IDs and matched TMDB/TVDB/external IDs. Adapters for Emby, Jellyfin and Plex resolve local media IDs, preview differences, create/update only explicitly CINR-managed collections, preserve user collections and media, report unmatched items. Capability checks per server; no guarantee of identical presentation. Plex movie and television libraries may require separate collections. Default read-only preview, opt-in writes, daily refresh, retry/backoff and audit. No deletion of media. Provider outages must not empty collections.
## Native clients
Expose provider directory, collection membership, artwork, provenance and region through CINR API. Native clients reuse same collection model and filter state, with accessible tiles and artwork subject to provider rights.
## Acceptance
Test GB vs US availability, overlapping membership, original HBO vs UK distribution, expired availability, missing external IDs, adapter failures, idempotent sync, user collection preservation and dry run. Verify TMDB/JustWatch terms and branding before release.
