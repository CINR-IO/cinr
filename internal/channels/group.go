// Package channels merges the quality versions of a live TV channel
// (for example "Sky Sports Football FHD", "... HD" and "... SD") into one.
package channels

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Stream is one entry from an M3U or Xtream playlist.
type Stream struct {
	ID       string
	Name     string
	Category string
	GuideID  string
	// Pin overrides automatic grouping: streams with the same pin form one
	// channel. It records a person merging or separating channels.
	Pin string
}

// Quality is the version named at the end of a stream's name. Higher is better.
type Quality int

const (
	Unknown Quality = iota
	SD
	HD
	FHD
	UHD
)

// Version is one playable stream inside a channel.
type Version struct {
	Quality Quality
	Stream  Stream
}

// Channel is what the viewer sees: one name with its versions, best first.
type Channel struct {
	// Key stays the same when the playlist is refreshed, so favourites and
	// other choices can refer to it.
	Key      string
	Name     string
	Category string
	Versions []Version
	// Review says why a person should check the grouping. Empty means no doubt.
	Review string
}

const (
	ReviewGuideID  = "versions have different guide IDs"
	ReviewUntagged = "a stream with the same name has no quality tag"
)

// A quality tag counts only at the end of a name, so "HD Movies" is untouched.
var qualityTag = regexp.MustCompile(`(?i)[\s|_-]+[\[(]?(4K|UHD|FHD|HD|SD)[\])]?\s*$`)

var qualities = map[string]Quality{"4K": UHD, "UHD": UHD, "FHD": FHD, "HD": HD, "SD": SD}

func split(name string) (string, Quality) {
	name = strings.TrimSpace(name)
	m := qualityTag.FindStringSubmatchIndex(name)
	if m == nil {
		return name, Unknown
	}
	return strings.TrimSpace(name[:m[0]]), qualities[strings.ToUpper(name[m[2]:m[3]])]
}

func normal(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Some providers put each quality in its own category ("Sports HD"), so the
// tag is removed from the category too.
func key(name, category string) string {
	category, _ = split(category)
	return normal(category) + "\x00" + normal(name)
}

// Group merges streams that share a name and category and differ by quality tag.
// Channels keep the playlist order of their first stream. Streams without a tag
// are never merged.
func Group(streams []Stream) []Channel {
	var out []Channel
	tagged := map[string]int{}
	pinned := map[string]int{}
	for _, s := range streams {
		name, q := split(s.Name)
		if s.Pin != "" {
			i, ok := pinned[s.Pin]
			if !ok {
				i = len(out)
				pinned[s.Pin] = i
				category, _ := split(s.Category)
				out = append(out, Channel{Key: hashKey("pin", s.Pin), Name: name, Category: category})
			}
			out[i].Versions = append(out[i].Versions, Version{q, s})
			continue
		}
		if q == Unknown {
			out = append(out, Channel{Name: name, Category: s.Category, Versions: []Version{{q, s}}})
			continue
		}
		k := key(name, s.Category)
		i, ok := tagged[k]
		if !ok {
			i = len(out)
			tagged[k] = i
			category, _ := split(s.Category)
			out = append(out, Channel{Key: hashKey("group", k), Name: name, Category: category})
		}
		out[i].Versions = append(out[i].Versions, Version{q, s})
	}
	for i := range out {
		c := &out[i]
		// Stable, so two streams of the same quality stay in order as backups.
		slices.SortStableFunc(c.Versions, func(a, b Version) int { return int(b.Quality - a.Quality) })
		if c.Versions[0].Stream.Pin != "" {
			continue // a person chose this grouping
		}
		if c.Versions[0].Quality == Unknown {
			if j, ok := tagged[key(c.Name, c.Category)]; ok {
				c.Review, out[j].Review = ReviewUntagged, ReviewUntagged
			}
			continue
		}
		if differentGuideIDs(c.Versions) {
			c.Review = ReviewGuideID
		}
	}
	untagged := map[string]int{}
	for i := range out {
		if out[i].Key != "" {
			continue
		}
		// Several streams can share a name, so number them in playlist order.
		k := key(out[i].Name, out[i].Category)
		untagged[k]++
		out[i].Key = hashKey("single", k+"\x00"+strconv.Itoa(untagged[k]))
	}
	return out
}

func hashKey(kind, value string) string {
	sum := sha256.Sum256([]byte(kind + "\x00" + value))
	return hex.EncodeToString(sum[:8])
}

func differentGuideIDs(versions []Version) bool {
	first := ""
	for _, v := range versions {
		id := normal(v.Stream.GuideID)
		if id == "" {
			continue
		}
		if first != "" && id != first {
			return true
		}
		first = id
	}
	return false
}
