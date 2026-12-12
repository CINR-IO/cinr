// Package media connects the media players and servers: Jellyfin, Emby, Silo
// and Audiobookshelf.
package media

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

// Kinds lists the apps in this package.
func Kinds() []apps.Kind {
	return []apps.Kind{
		{ID: "jellyfin", Name: "Jellyfin", Module: "players", Fields: []string{"api_key"}, New: newJellyfin},
		{ID: "emby", Name: "Emby", Module: "players", Fields: []string{"api_key"}, New: newEmby},
		{ID: "silo", Name: "Silo", Module: "players", Fields: []string{}, New: newSilo},
		{ID: "audiobookshelf", Name: "Audiobookshelf", Module: "audiobooks", Fields: []string{"api_key"}, New: newAudiobookshelf},
	}
}

type browser struct {
	http   *outbound.Client
	header http.Header
}

func newBrowser(s apps.Settings, name, value string) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &browser{c, http.Header{name: {value}}}, nil
}

func newJellyfin(s apps.Settings) (apps.App, error) {
	return newBrowser(s, "Authorization", `MediaBrowser Token="`+strings.ReplaceAll(s.APIKey, `"`, "")+`"`)
}

func newEmby(s apps.Settings) (apps.App, error) {
	return newBrowser(s, "X-Emby-Token", s.APIKey)
}

func (a *browser) do(ctx context.Context, method, path string, out any) error {
	return a.http.Do(ctx, outbound.Request{Method: method, Path: path, Header: a.header}, out)
}

func (a *browser) Test(ctx context.Context) (apps.Info, error) {
	var v struct{ Version string }
	if err := a.do(ctx, "GET", "/System/Info", &v); err != nil {
		return apps.Info{}, err
	}
	if v.Version == "" {
		return apps.Info{}, errors.New("this does not look like a media server")
	}
	return apps.Info{Version: v.Version}, nil
}

func (a *browser) Stats(ctx context.Context) ([]apps.Stat, error) {
	var v struct{ MovieCount, SeriesCount, EpisodeCount float64 }
	if err := a.do(ctx, "GET", "/Items/Counts", &v); err != nil {
		return nil, err
	}
	return []apps.Stat{{Label: "Movies", Value: v.MovieCount}, {Label: "Series", Value: v.SeriesCount}, {Label: "Episodes", Value: v.EpisodeCount}}, nil
}

func (a *browser) Sessions(ctx context.Context) ([]apps.Session, error) {
	var sessions []struct {
		UserName       string
		DeviceName     string
		NowPlayingItem *struct{ Name, SeriesName string }
		PlayState      struct{ IsPaused bool }
	}
	if err := a.do(ctx, "GET", "/Sessions", &sessions); err != nil {
		return nil, err
	}
	out := []apps.Session{}
	for _, s := range sessions {
		if s.NowPlayingItem == nil {
			continue
		}
		title := s.NowPlayingItem.Name
		if s.NowPlayingItem.SeriesName != "" {
			title = s.NowPlayingItem.SeriesName + ": " + title
		}
		out = append(out, apps.Session{User: s.UserName, Device: s.DeviceName, Title: title, Paused: s.PlayState.IsPaused})
	}
	return out, nil
}

func (a *browser) Actions(context.Context) ([]apps.Action, error) {
	return []apps.Action{{ID: "scan", Name: "Scan libraries"}}, nil
}

func (a *browser) Run(ctx context.Context, id string) error {
	if id != "scan" {
		return apps.Invalid("action")
	}
	return a.do(ctx, "POST", "/Library/Refresh", nil)
}

// silo is only checked for reachability here. TVs sign in to Silo directly, so
// CINR holds no Silo credentials.
type silo struct{ http *outbound.Client }

func newSilo(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &silo{c}, nil
}

func (a *silo) Test(ctx context.Context) (apps.Info, error) {
	var v struct {
		Major   int    `json:"api_major"`
		Version string `json:"server_version"`
	}
	if err := a.http.Do(ctx, outbound.Request{Path: "/api/v2/system/info"}, &v); err != nil {
		return apps.Info{}, err
	}
	if v.Major != 2 {
		return apps.Info{}, errors.New("this is not a Silo server with the version 2 API")
	}
	return apps.Info{Version: v.Version}, nil
}

type audiobookshelf struct {
	http   *outbound.Client
	header http.Header
}

func newAudiobookshelf(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &audiobookshelf{c, http.Header{"Authorization": {"Bearer " + s.APIKey}}}, nil
}

func (a *audiobookshelf) do(ctx context.Context, method, path string, q url.Values, out any) error {
	return a.http.Do(ctx, outbound.Request{Method: method, Path: path, Query: q, Header: a.header}, out)
}

type shelf struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (a *audiobookshelf) libraries(ctx context.Context) ([]shelf, error) {
	var v struct {
		Libraries []shelf `json:"libraries"`
	}
	err := a.do(ctx, "GET", "/api/libraries", nil, &v)
	return v.Libraries, err
}

func (a *audiobookshelf) Test(ctx context.Context) (apps.Info, error) {
	var status struct {
		Version string `json:"serverVersion"`
	}
	if err := a.do(ctx, "GET", "/status", nil, &status); err != nil {
		return apps.Info{}, err
	}
	// The status page needs no key, so list libraries to check it.
	if _, err := a.libraries(ctx); err != nil {
		return apps.Info{}, err
	}
	return apps.Info{Version: status.Version}, nil
}

const maxItems = 20000

// Library lists the items in every library.
func (a *audiobookshelf) Library(ctx context.Context) ([]apps.Item, error) {
	libraries, err := a.libraries(ctx)
	if err != nil {
		return nil, err
	}
	out := []apps.Item{}
	for _, l := range libraries {
		for page, seen := 0, 0; len(out) < maxItems; page++ {
			var v struct {
				Total   int `json:"total"`
				Results []struct {
					ID    string `json:"id"`
					Media struct {
						Metadata struct {
							Title  string `json:"title"`
							Author string `json:"authorName"`
							Year   string `json:"publishedYear"`
						} `json:"metadata"`
					} `json:"media"`
				} `json:"results"`
			}
			q := url.Values{"limit": {"500"}, "page": {strconv.Itoa(page)}, "minified": {"1"}}
			if err := a.do(ctx, "GET", "/api/libraries/"+url.PathEscape(l.ID)+"/items", q, &v); err != nil {
				return nil, err
			}
			for _, r := range v.Results {
				m := r.Media.Metadata
				year, _ := strconv.Atoi(m.Year)
				out = append(out, apps.Item{ID: r.ID, Title: m.Title, Subtitle: m.Author, Year: year, Have: 1, Total: 1})
			}
			seen += len(v.Results)
			if len(v.Results) == 0 || seen >= v.Total {
				break
			}
		}
	}
	return out, nil
}

func (a *audiobookshelf) Actions(ctx context.Context) ([]apps.Action, error) {
	libraries, err := a.libraries(ctx)
	if err != nil {
		return nil, err
	}
	out := []apps.Action{}
	for _, l := range libraries {
		out = append(out, apps.Action{ID: l.ID, Name: "Scan " + l.Name})
	}
	return out, nil
}

func (a *audiobookshelf) Run(ctx context.Context, id string) error {
	libraries, err := a.libraries(ctx)
	if err != nil {
		return err
	}
	for _, l := range libraries {
		if l.ID == id {
			return a.do(ctx, "POST", "/api/libraries/"+url.PathEscape(id)+"/scan", nil, nil)
		}
	}
	return apps.Invalid("action")
}
