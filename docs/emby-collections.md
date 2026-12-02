# Emby collections

Configure `EMBY_URL`, `EMBY_API_KEY` and `TMDB_API_KEY` in the private `.env` file,
then recreate CINR to apply environment changes. Use a test Emby server during
initial evaluation. Set the server base URL rather than its `/web` interface URL;
include a base-path prefix only if the server requires it.

## Workflow

1. Test the Emby connection in Collections.
2. Create a collection with a region and provider.
3. Refresh CINR membership from the independent catalogue and regional TMDB availability.
4. Preview the titles matched to the Emby library and the proposed additions/removals.
5. Explicitly publish the reviewed preview.

Emby is not the catalogue source of truth. Missing external IDs or unmatched titles
are reported/skipped rather than guessed. Publication checks recorded collection
ownership and current state; stale previews must be regenerated. Existing user
collections are outside CINR's management scope. Removing membership does not delete media.

Configuring Emby also permits refresh requests after successful imports. These are
writes to the selected server. Jellyfin/Plex adapters, advanced artwork controls and
original-network collection rules are not currently implemented.

See [streaming collection semantics](streaming-collections.md) and
[implementation status](ALPHA_IMPLEMENTATION.md).
