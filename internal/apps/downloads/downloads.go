// Package downloads connects the Usenet and torrent clients, and Prowlarr for
// indexers.
package downloads

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps"
)

// Kinds lists the apps in this package.
func Kinds() []apps.Kind {
	return []apps.Kind{
		{ID: "sabnzbd", Name: "SABnzbd", Module: "downloads", Fields: []string{"api_key"}, New: newSABnzbd},
		{ID: "nzbget", Name: "NZBGet", Module: "downloads", Fields: []string{"username", "password"}, New: newNZBGet},
		{ID: "qbittorrent", Name: "qBittorrent", Module: "downloads", Fields: []string{"username", "password", "api_key"}, New: newQBittorrent},
		{ID: "transmission", Name: "Transmission", Module: "downloads", Fields: []string{"username", "password"}, New: newTransmission},
		{ID: "deluge", Name: "Deluge", Module: "downloads", Fields: []string{"password"}, New: newDeluge},
		{ID: "prowlarr", Name: "Prowlarr", Module: "downloads", Fields: []string{"api_key"}, New: newProwlarr},
	}
}

// Protocol is what an app downloads: "usenet", "torrent", or "" when it is not
// a download client.
func Protocol(app string) string {
	switch app {
	case "sabnzbd", "nzbget":
		return "usenet"
	case "qbittorrent", "transmission", "deluge":
		return "torrent"
	}
	return ""
}

var infoHash = regexp.MustCompile(`^([0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

// torrentID rejects anything but a hash, because clients treat words such as
// "all" as every torrent.
func torrentID(id string) error {
	if !infoHash.MatchString(id) {
		return apps.Invalid("torrent ID")
	}
	return nil
}

// flexible reads a number that a client may send as text or as a boolean.
type flexible float64

func (f *flexible) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch t := v.(type) {
	case float64:
		*f = flexible(t)
	case bool:
		*f = 0
		if t {
			*f = 1
		}
	case string:
		// Unreadable text counts as zero so one odd field cannot hide a queue.
		n, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		*f = flexible(n)
	}
	return nil
}
