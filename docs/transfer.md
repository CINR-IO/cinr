# Transfer architecture

CINR delegates downloads to SABnzbd, NZBGet, qBittorrent, Transmission or
Deluge. The application persists submission and queue state, reconciles remote
progress and completion, blocks failed releases, maps paths and imports completed
media while retaining sources.

## Extension requirements

A new client is a connector in `internal/apps/downloads` that implements
`apps.Downloader`, and `apps.Control` if it can pause and remove. It should
preserve stable job identities, support restart recovery and validate any value it
passes back to the client. Native Usenet and BitTorrent engines remain deferred.

Only acquire authorised content. Source data must not be automatically deleted as
an assumed consequence of successful import. See [implementation status](ALPHA_IMPLEMENTATION.md).
