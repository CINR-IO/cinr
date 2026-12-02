# Transfer architecture

CINR currently delegates downloads to SABnzbd and qBittorrent. The application
persists submission/queue state, reconciles remote progress and completion, blocks
failed releases, maps paths and imports completed media while retaining sources.
The driver contract and registry under `internal/transfer` are extension interfaces;
not every transfer capability is implemented through that registry yet.

## Extension requirements

Additional drivers should preserve stable job identities, support restart recovery,
validate output paths and expose capabilities explicitly. Pause/resume, priority and
bandwidth controls should not be advertised unless the selected adapter implements them.

NZBGet, Transmission and Deluge adapters are not currently provided. Native Usenet
and BitTorrent engines remain deferred. Future engines would require protocol-specific
verification, extraction/seeding controls and appropriate network binding, using
AGPL-compatible dependencies.

Only acquire authorised content. Source data must not be automatically deleted as
an assumed consequence of successful import. See [implementation status](ALPHA_IMPLEMENTATION.md).
