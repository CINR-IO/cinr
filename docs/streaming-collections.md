# Streaming collections

CINR distinguishes **regional streaming availability** from a title's original
network or production company. A network association does not imply present-day
availability in a particular region.

## Implemented behaviour

Collections derive membership from CINR's independent catalogue and TMDB subscription
provider data for the selected region. Discovery and collection controls allow an
operator to choose a region/provider explicitly. Availability attribution references
TMDB and JustWatch. Do not assume a region from the deployment's host location.

Emby publication resolves catalogue identifiers to server-local items, previews
changes and manages only recorded CINR-owned collections. Unmatched titles are not
invented, previews can become stale, and external failures must not silently remove
media. Daily refresh concerns CINR membership; publication remains an explicit action.

## Extension goals

Custom artwork, exclusions, manual overrides, original-network rules, richer
availability filters and other media-server adapters are future scope. Native clients
should reuse the catalogue and collection model rather than maintaining independent
membership decisions.

## Acceptance considerations

Cover multiple regions, overlapping providers, expired availability, missing IDs,
server failures, repeated publication, collection ownership and preview invalidation.
Check applicable TMDB/JustWatch attribution and branding requirements before release.

See [Emby workflow](emby-collections.md) and [current limitations](ALPHA_IMPLEMENTATION.md).
