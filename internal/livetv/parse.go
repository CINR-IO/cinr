package livetv

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// entry is one live stream as stored. Xtream entries have no URL because it is
// built from the login when a TV asks for it.
type entry struct {
	ID       string `json:"i"`
	Name     string `json:"n"`
	Category string `json:"c,omitempty"`
	GuideID  string `json:"g,omitempty"`
	Logo     string `json:"l,omitempty"`
	URL      string `json:"u,omitempty"`
}

const (
	maxStreams = 100_000
	maxLine    = 1 << 20
)

var attribute = regexp.MustCompile(`([A-Za-z0-9_-]+)="([^"]*)"`)

// onDemand marks films and episodes, which many playlists mix in with live TV.
func onDemand(u *url.URL) bool {
	path := strings.ToLower(u.Path)
	if strings.Contains(path, "/movie/") || strings.Contains(path, "/series/") {
		return true
	}
	for _, ext := range []string{".mp4", ".mkv", ".avi", ".mov", ".m4v"} {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

func webURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	return u, err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
}

// displayName is the text after the first comma that is not inside quotes.
func displayName(line string) string {
	quoted := false
	for i, r := range line {
		switch r {
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				return strings.TrimSpace(line[i+1:])
			}
		}
	}
	return ""
}

// parseM3U reads the live streams, the films and series, and the guide address,
// if the list names one.
func parseM3U(r io.Reader) (streams []entry, vod catalogue, guide string, err error) {
	var films vodBuilder
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), maxLine)
	var next entry
	var group string
	seen := map[string]int{}
	header := false
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		switch {
		case line == "":
		case strings.HasPrefix(line, "#EXTM3U"):
			header = true
			for _, m := range attribute.FindAllStringSubmatch(line, -1) {
				if key := strings.ToLower(m[1]); key == "url-tvg" || key == "x-tvg-url" {
					guide, _, _ = strings.Cut(m[2], ",")
				}
			}
		case strings.HasPrefix(line, "#EXTINF:"):
			header = true
			next, group = entry{Name: displayName(line)}, ""
			for _, m := range attribute.FindAllStringSubmatch(line, -1) {
				switch strings.ToLower(m[1]) {
				case "tvg-id":
					next.GuideID = m[2]
				case "tvg-logo":
					next.Logo = m[2]
				case "group-title":
					next.Category = m[2]
				case "tvg-name":
					if next.Name == "" {
						next.Name = m[2]
					}
				}
			}
		case strings.HasPrefix(line, "#EXTGRP:"):
			group = strings.TrimSpace(strings.TrimPrefix(line, "#EXTGRP:"))
		case strings.HasPrefix(line, "#"):
		default:
			u, ok := webURL(line)
			if next.Category == "" {
				next.Category = group
			}
			next.URL = line
			if ok && next.Name != "" && onDemand(u) {
				films.add(next, u)
			} else if ok && next.Name != "" {
				// The ID ignores the address, which may hold a changing token.
				identity := next.Name + "\x00" + next.Category + "\x00" + next.GuideID
				seen[identity]++
				sum := sha256.Sum256([]byte(identity + "\x00" + strconv.Itoa(seen[identity])))
				next.ID = hex.EncodeToString(sum[:8])
				if len(streams) == maxStreams {
					return nil, vod, "", errors.New("the playlist has too many channels")
				}
				streams = append(streams, next)
			}
			next, group = entry{}, ""
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, vod, "", errors.New("the playlist could not be read")
	}
	if !header {
		return nil, vod, "", errors.New("this is not an M3U playlist")
	}
	return streams, films.done(), guide, nil
}
