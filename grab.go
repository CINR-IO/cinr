package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/CINR-IO/cinr/internal/apps/downloads"
	"github.com/CINR-IO/cinr/internal/quality"
)

// requestTarget reads ?season= and ?episode=.
func requestTarget(r *http.Request) (target, error) {
	w := wholeTitle
	for name, field := range map[string]*int{"season": &w.Season, "episode": &w.Episode} {
		raw := r.URL.Query().Get(name)
		if raw == "" {
			continue
		}
		n, e := strconv.Atoi(raw)
		if e != nil || n < 0 || n > 100000 {
			return w, errors.New("invalid " + name)
		}
		*field = n
	}
	if w.Episode > 0 && w.Season < 0 {
		return w, errors.New("name the season with the episode")
	}
	return w, nil
}

// clientFor picks the download client for a protocol: the one chosen for
// automatic search, otherwise the first that can take it.
func (a *acquisition) clientFor(protocol string) int64 {
	var raw string
	var s searchAutomation
	if a.db.QueryRow("SELECT value FROM settings WHERE key='search_automation'").Scan(&raw) == nil {
		json.Unmarshal([]byte(raw), &s)
	}
	chosen := s.UsenetClient
	if protocol == "torrent" {
		chosen = s.TorrentClient
	}
	if chosen != 0 {
		return chosen
	}
	list, e := a.conns.List()
	if e != nil {
		return 0
	}
	for _, c := range list {
		if downloads.Protocol(c.App) == protocol {
			return c.ID
		}
	}
	return 0
}

// grab searches and sends the best accepted releases to a download client.
// wanted lists the episodes still needed; a film has the single key "0:0".
func (a *acquisition) grab(ctx context.Context, id int64, w target, wanted map[string]bool) ([]string, error) {
	t, _, e := a.title(id)
	if e != nil {
		return nil, errors.New("this title has no quality profile")
	}
	found, e := a.searchFor(ctx, id, w)
	if e != nil {
		return nil, e
	}
	left := map[string]bool{}
	for k, v := range wanted {
		left[k] = v
	}
	// A season pack is only worth it when more than one of its episodes is wanted.
	perSeason := map[int]int{}
	for k := range left {
		season, _ := splitEpisodeKey(k)
		perSeason[season]++
	}
	grabbed := []string{}
	var failure error
	take := func(packs bool) {
		for _, c := range found {
			if !c.Decision.Accepted || len(left) == 0 {
				continue
			}
			r := quality.Parse(c.Release.Title)
			covers := []string{}
			switch {
			case t.Kind == "movie":
				covers = []string{"0:0"}
			case r.Pack:
				if !packs || perSeason[r.Season] < 2 {
					continue
				}
				for k := range left {
					if season, _ := splitEpisodeKey(k); season == r.Season {
						covers = append(covers, k)
					}
				}
			case len(r.Episodes) == 1:
				if k := episodeKey(r.Season, r.Episodes[0]); left[k] {
					covers = []string{k}
				}
			}
			if len(covers) == 0 {
				continue
			}
			client := a.clientFor(c.Release.Protocol)
			if client == 0 {
				failure = errors.New("add a " + c.Release.Protocol + " download client first")
				continue
			}
			if _, e := a.submit(ctx, c.ID, client); e != nil {
				failure = e
				continue
			}
			for _, k := range covers {
				delete(left, k)
			}
			grabbed = append(grabbed, c.Release.Title)
		}
	}
	take(true)
	take(false)
	if len(grabbed) == 0 {
		return grabbed, failure
	}
	return grabbed, nil
}
