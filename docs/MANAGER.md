# Series and films

This covers running series and films inside CINR. If you keep Sonarr and Radarr,
set those modules to **Use my own app** under **Settings > Modules** and connect
them instead.

Setup walks through folders, the TMDB key, downloads and quality. Run it again
from **Settings > Run setup**. CINR expects the TMDB v3 API key from
[your TMDB settings](https://www.themoviedb.org/settings/api), not the Read
Access Token.

## Library folders

**Settings > Library folders.** Folders are paths inside the container under
`/data`, such as `/data/tv` and `/data/movies`. They must exist, must not be
links and must not overlap.

On the Series and Films pages, **Quality profiles** sets what to accept and
**Identify files** matches what is already on disk. Match anything it was unsure
of on the **Files** page, which can also unmatch or delete a file. Files holding
several episodes are not fully supported yet.

## Indexers

**Settings > Indexers.** Enter the Newznab (Usenet) or Torznab (torrent) API
address without query parameters, its key and categories (usually 2000 for films,
5000 for series). For Prowlarr, use the address of one indexer, such as
`http://prowlarr:9696/1/api`.

## Download clients

**Settings > Download clients:** SABnzbd, NZBGet, qBittorrent, Transmission or
Deluge. Give CINR its own category, and test the connection.

CINR must see the finished files. If the client reports a different path from the
one CINR has, fill in **Paths differ between containers**. For example, a client
reporting `/test-downloads/complete/file.mkv`, whose folder CINR mounts at
`/downloads`, maps `/test-downloads` to `/downloads`. Mapping only rewrites the
path; it does not move files between machines.

CINR checks its own downloads about every 30 seconds. Sources are kept, so
torrents keep seeding. Stopping tracking leaves the download and its files.

## Imports and naming

Finished downloads are imported automatically. **Settings > Manual import**
brings in a file under `/downloads`: pick the title, preview, then apply.
**Settings > File naming** sets the names. Start with copy; hardlinks need a
filesystem and mounts that support them.

Imports keep the source, check the real file size and verify checksums. Earlier
versions are kept too, and may show separately in your media server.

## Automatic searches

**Settings > Automatic searches.** Check paths and profiles first, then turn it
on. It runs about every 15 minutes for monitored titles.

## Moving from Sonarr or Radarr

Set the source's address and API key in the [settings](INSTALL.md#settings), then
open **Settings > Move from Sonarr or Radarr**. Discover, map each source folder
to a CINR folder, preview, resolve what is flagged and import.

The source is only read. No media is copied, and files are linked only where CINR
can see them. Custom formats and naming rules that CINR cannot express are kept
and flagged, not approximated.

## Collections and Emby

Set `EMBY_URL` (without `/web`) and `EMBY_API_KEY`. CINR then asks Emby to refresh
after imports and can publish collections from **Settings > Collections**:

1. Test the connection.
2. Create a collection for a region and streaming provider.
3. Refresh its members from your catalogue.
4. Preview what will be added and removed, then publish.

Membership means a title is available on that provider in that region, according
to TMDB and JustWatch. It is not the title's original network. CINR only changes
collections it created, reports titles it cannot match, and never deletes media.
An out-of-date preview must be made again. Jellyfin and Plex publishing are not
supported.
