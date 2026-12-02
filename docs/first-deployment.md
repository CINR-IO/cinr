# Deployment acceptance checklist

Start with [Docker installation](INSTALL.md) or the [NAS guide](UGREEN_INSTALL.md).
Use separate evaluation storage and services. The following checklist is for an
operator validating a deployment, not a declaration of feature parity.

- Confirm the image builds and the container becomes healthy.
- Confirm administrator login and viewer restrictions.
- Configure non-overlapping roots, metadata access and quality profiles.
- Identify a small copied library subset and review unresolved matches.
- Test indexer/client connectivity and downloader prefix mapping.
- Review a release, submit an authorised test download and verify completed import.
- Check source retention, naming, size policies, queue history and restart persistence.
- If migrating, preview mappings/conflicts and review unsupported source rules.
- If using Emby, verify refreshes and preview collection changes before publication.
- Create a snapshot and verify offline restore using isolated storage.

Migration discovery reads source APIs and import writes CINR's database. Indexer and
client credentials are configured separately. Keep the source installation unchanged
during evaluation and use [the implementation checklist](ALPHA_IMPLEMENTATION.md)
to understand remaining matching/review limitations.
