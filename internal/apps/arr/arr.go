// Package arr connects Sonarr, Radarr and Chaptarr, which share the same API
// shape.
package arr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

// Kinds lists the apps in this package.
func Kinds() []apps.Kind {
	return []apps.Kind{
		{ID: "sonarr", Name: "Sonarr", Module: "series", Fields: []string{"api_key"}, New: builder(sonarr)},
		{ID: "radarr", Name: "Radarr", Module: "movies", Fields: []string{"api_key"}, New: builder(radarr)},
		{ID: "chaptarr", Name: "Chaptarr", Module: "audiobooks", Fields: []string{"api_key"}, New: newChaptarr},
	}
}

type api struct {
	http *outbound.Client
	key  string
	base string // "/api/v3" or "/api/v1"
}

func newAPI(s apps.Settings, base string) (api, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return api{}, err
	}
	return api{c, s.APIKey, base}, nil
}

func (a *api) do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	return a.http.Do(ctx, outbound.Request{Method: method, Path: a.base + path, Query: q, JSON: body, Header: http.Header{"X-Api-Key": {a.key}}}, out)
}

func (a *api) get(ctx context.Context, path string, q url.Values, out any) error {
	return a.do(ctx, "GET", path, q, nil, out)
}

// Test reports the app's version.
func (a *api) Test(ctx context.Context) (apps.Info, error) {
	var v apps.Info
	if err := a.get(ctx, "/system/status", nil, &v); err != nil {
		return v, err
	}
	if v.Version == "" {
		return v, errors.New("this does not look like a supported app")
	}
	return v, nil
}

func (a *api) command(ctx context.Context, body map[string]any) error {
	return a.do(ctx, "POST", "/command", nil, body, nil)
}

func number(id string) (int, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n < 1 {
		return 0, apps.Invalid("ID")
	}
	return n, nil
}

type image struct {
	Type   string `json:"coverType"`
	Remote string `json:"remoteUrl"`
}

// poster uses only public artwork links, because local ones need the API key.
func poster(images []image) string {
	for _, i := range images {
		if (i.Type == "poster" || i.Type == "cover") && strings.HasPrefix(i.Remote, "https://") {
			return i.Remote
		}
	}
	return ""
}

// Jobs reads the import queue, which is what the app is downloading now.
func (a *api) Jobs(ctx context.Context) ([]apps.Job, error) {
	var page struct {
		Records []struct {
			ID     int     `json:"id"`
			Title  string  `json:"title"`
			Status string  `json:"status"`
			State  string  `json:"trackedDownloadState"`
			Size   float64 `json:"size"`
			Left   float64 `json:"sizeleft"`
			Error  string  `json:"errorMessage"`
		} `json:"records"`
	}
	if err := a.get(ctx, "/queue", url.Values{"page": {"1"}, "pageSize": {"500"}}, &page); err != nil {
		return nil, err
	}
	out := []apps.Job{}
	for _, r := range page.Records {
		job := apps.Job{ID: strconv.Itoa(r.ID), Name: r.Title, State: apps.Downloading, Size: int64(r.Size), Error: r.Error}
		if r.Size > 0 {
			job.Progress = 1 - r.Left/r.Size
		}
		switch {
		case r.Status == "failed" || r.State == "failed" || r.State == "failedPending":
			job.State = apps.Failed
		case r.Status == "paused":
			job.State = apps.Paused
		case r.Status == "queued" || r.Status == "delay":
			job.State = apps.Queued
		case r.Status == "completed":
			job.State = apps.Processing
		}
		out = append(out, job)
	}
	return out, nil
}

// Options lists quality profiles and root folders.
func (a *api) Options(ctx context.Context) (apps.Options, error) {
	out := apps.Options{Profiles: []apps.Choice{}, RootFolders: []apps.Choice{}}
	var profiles []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	if err := a.get(ctx, "/qualityprofile", nil, &profiles); err != nil {
		return out, err
	}
	var folders []struct {
		Path string `json:"path"`
	}
	if err := a.get(ctx, "/rootfolder", nil, &folders); err != nil {
		return out, err
	}
	for _, p := range profiles {
		out.Profiles = append(out.Profiles, apps.Choice{ID: strconv.Itoa(p.ID), Name: p.Name})
	}
	for _, f := range folders {
		out.RootFolders = append(out.RootFolders, apps.Choice{ID: f.Path, Name: f.Path})
	}
	return out, nil
}

// flavor is what differs between Sonarr and Radarr.
type flavor struct {
	resource      string // "series" or "movie"
	idPrefix      string // lookup term for one external ID
	idField       string // external ID field
	monitorIDs    string // field in the bulk editor
	addSearch     string // addOptions flag
	searchCommand func(id int) map[string]any
}

var sonarr = flavor{
	resource: "series", idPrefix: "tvdb:", idField: "tvdbId", monitorIDs: "seriesIds", addSearch: "searchForMissingEpisodes",
	searchCommand: func(id int) map[string]any { return map[string]any{"name": "SeriesSearch", "seriesId": id} },
}

var radarr = flavor{
	resource: "movie", idPrefix: "tmdb:", idField: "tmdbId", monitorIDs: "movieIds", addSearch: "searchForMovie",
	searchCommand: func(id int) map[string]any { return map[string]any{"name": "MoviesSearch", "movieIds": []int{id}} },
}

type media struct {
	api
	f flavor
}

func builder(f flavor) func(apps.Settings) (apps.App, error) {
	return func(s apps.Settings) (apps.App, error) {
		a, err := newAPI(s, "/api/v3")
		if err != nil {
			return nil, err
		}
		return &media{a, f}, nil
	}
}

type record struct {
	ID         int     `json:"id"`
	Title      string  `json:"title"`
	Year       int     `json:"year"`
	Monitored  bool    `json:"monitored"`
	TVDB       int     `json:"tvdbId"`
	TMDB       int     `json:"tmdbId"`
	HasFile    bool    `json:"hasFile"`
	Network    string  `json:"network"`
	Studio     string  `json:"studio"`
	Images     []image `json:"images"`
	Statistics struct {
		Have  int `json:"episodeFileCount"`
		Total int `json:"episodeCount"`
	} `json:"statistics"`
}

func (a *media) item(r record) apps.Item {
	item := apps.Item{Title: r.Title, Year: r.Year, Monitored: r.Monitored, Poster: poster(r.Images)}
	if r.ID > 0 {
		item.ID = strconv.Itoa(r.ID)
	}
	if a.f.resource == "series" {
		item.ExternalID, item.Subtitle = strconv.Itoa(r.TVDB), r.Network
		item.Have, item.Total = r.Statistics.Have, r.Statistics.Total
		return item
	}
	item.ExternalID, item.Subtitle, item.Total = strconv.Itoa(r.TMDB), r.Studio, 1
	if r.HasFile {
		item.Have = 1
	}
	return item
}

func (a *media) list(ctx context.Context, path string, q url.Values) ([]apps.Item, error) {
	var records []record
	if err := a.get(ctx, path, q, &records); err != nil {
		return nil, err
	}
	out := make([]apps.Item, 0, len(records))
	for _, r := range records {
		out = append(out, a.item(r))
	}
	return out, nil
}

// Library lists every series or film.
func (a *media) Library(ctx context.Context) ([]apps.Item, error) {
	return a.list(ctx, "/"+a.f.resource, nil)
}

// Lookup searches the metadata source. Results already added have an ID.
func (a *media) Lookup(ctx context.Context, term string) ([]apps.Item, error) {
	return a.list(ctx, "/"+a.f.resource+"/lookup", url.Values{"term": {term}})
}

// Add posts the app's own lookup result back with the chosen settings.
func (a *media) Add(ctx context.Context, r apps.AddRequest) error {
	external, err := number(r.ExternalID)
	if err != nil {
		return err
	}
	profile, err := number(r.Profile)
	if err != nil || r.RootFolder == "" {
		return errors.New("choose a quality profile and root folder")
	}
	var found []map[string]any
	if err := a.get(ctx, "/"+a.f.resource+"/lookup", url.Values{"term": {a.f.idPrefix + r.ExternalID}}, &found); err != nil {
		return err
	}
	for _, entry := range found {
		if id, _ := entry[a.f.idField].(float64); int(id) != external {
			continue
		}
		if existing, _ := entry["id"].(float64); existing > 0 {
			return errors.New("already in the library")
		}
		entry["qualityProfileId"] = profile
		entry["rootFolderPath"] = r.RootFolder
		entry["monitored"] = r.Monitored
		entry["addOptions"] = map[string]any{a.f.addSearch: r.Search}
		if a.f.resource == "series" {
			entry["seasonFolder"] = true
		}
		return a.do(ctx, "POST", "/"+a.f.resource, nil, entry, nil)
	}
	return errors.New("no result has that ID")
}

// SetMonitored changes monitoring for one title.
func (a *media) SetMonitored(ctx context.Context, id string, monitored bool) error {
	n, err := number(id)
	if err != nil {
		return err
	}
	return a.do(ctx, "PUT", "/"+a.f.resource+"/editor", nil, map[string]any{a.f.monitorIDs: []int{n}, "monitored": monitored}, nil)
}

// SearchNow asks the app to search for one title.
func (a *media) SearchNow(ctx context.Context, id string) error {
	n, err := number(id)
	if err != nil {
		return err
	}
	return a.command(ctx, a.f.searchCommand(n))
}

// Calendar lists episodes or releases between two dates.
func (a *media) Calendar(ctx context.Context, from, to time.Time) ([]apps.Event, error) {
	q := url.Values{"start": {from.Format(time.RFC3339)}, "end": {to.Format(time.RFC3339)}, "includeSeries": {"true"}}
	var entries []struct {
		Title    string    `json:"title"`
		HasFile  bool      `json:"hasFile"`
		Season   int       `json:"seasonNumber"`
		Episode  int       `json:"episodeNumber"`
		AirDate  time.Time `json:"airDateUtc"`
		Cinemas  time.Time `json:"inCinemas"`
		Digital  time.Time `json:"digitalRelease"`
		Physical time.Time `json:"physicalRelease"`
		Series   struct {
			Title string `json:"title"`
		} `json:"series"`
	}
	if err := a.get(ctx, "/calendar", q, &entries); err != nil {
		return nil, err
	}
	out := []apps.Event{}
	for _, e := range entries {
		event := apps.Event{Title: e.Title, Date: e.AirDate, Have: e.HasFile}
		if a.f.resource == "series" {
			event.Title = e.Series.Title
			event.Subtitle = fmt.Sprintf("S%02dE%02d %s", e.Season, e.Episode, e.Title)
		} else {
			// A film has several dates; show the one inside the window.
			for _, d := range []time.Time{e.Digital, e.Physical, e.Cinemas} {
				if !d.Before(from) && !d.After(to) {
					event.Date = d
					break
				}
			}
		}
		if !event.Date.IsZero() {
			out = append(out, event)
		}
	}
	return out, nil
}

// chaptarr is a Readarr fork for ebooks and audiobooks. It is in beta, so only
// reading, monitoring and searching are offered.
type chaptarr struct{ api }

func newChaptarr(s apps.Settings) (apps.App, error) {
	a, err := newAPI(s, "/api/v1")
	if err != nil {
		return nil, err
	}
	return &chaptarr{a}, nil
}

type book struct {
	ID         int       `json:"id"`
	Title      string    `json:"title"`
	Author     string    `json:"authorTitle"`
	ForeignID  string    `json:"foreignBookId"`
	Monitored  bool      `json:"monitored"`
	Released   time.Time `json:"releaseDate"`
	Images     []image   `json:"images"`
	Statistics struct {
		Files int `json:"bookFileCount"`
	} `json:"statistics"`
	AuthorInfo struct {
		Name string `json:"authorName"`
	} `json:"author"`
}

func (b book) item() apps.Item {
	item := apps.Item{ExternalID: b.ForeignID, Title: b.Title, Subtitle: b.AuthorInfo.Name, Monitored: b.Monitored, Poster: poster(b.Images), Total: 1}
	if item.Subtitle == "" {
		item.Subtitle = b.Author
	}
	if b.ID > 0 {
		item.ID = strconv.Itoa(b.ID)
	}
	if !b.Released.IsZero() {
		item.Year = b.Released.Year()
	}
	if b.Statistics.Files > 0 {
		item.Have = 1
	}
	return item
}

func (a *chaptarr) list(ctx context.Context, path string, q url.Values) ([]apps.Item, error) {
	var raw json.RawMessage
	if err := a.get(ctx, path, q, &raw); err != nil {
		return nil, err
	}
	var books []book
	if err := json.Unmarshal(raw, &books); err != nil {
		return nil, errors.New("Chaptarr sent an unexpected list")
	}
	out := make([]apps.Item, 0, len(books))
	for _, b := range books {
		out = append(out, b.item())
	}
	return out, nil
}

func (a *chaptarr) Library(ctx context.Context) ([]apps.Item, error) {
	return a.list(ctx, "/book", url.Values{"include": {"author"}})
}

func (a *chaptarr) Lookup(ctx context.Context, term string) ([]apps.Item, error) {
	return a.list(ctx, "/book/lookup", url.Values{"term": {term}})
}

func (a *chaptarr) SetMonitored(ctx context.Context, id string, monitored bool) error {
	n, err := number(id)
	if err != nil {
		return err
	}
	return a.do(ctx, "PUT", "/book/monitor", nil, map[string]any{"bookIds": []int{n}, "monitored": monitored}, nil)
}

func (a *chaptarr) SearchNow(ctx context.Context, id string) error {
	n, err := number(id)
	if err != nil {
		return err
	}
	return a.command(ctx, map[string]any{"name": "BookSearch", "bookIds": []int{n}})
}

func (a *chaptarr) Calendar(ctx context.Context, from, to time.Time) ([]apps.Event, error) {
	q := url.Values{"start": {from.Format(time.RFC3339)}, "end": {to.Format(time.RFC3339)}, "includeAuthor": {"true"}}
	var books []book
	if err := a.get(ctx, "/calendar", q, &books); err != nil {
		return nil, err
	}
	out := []apps.Event{}
	for _, b := range books {
		item := b.item()
		out = append(out, apps.Event{Title: item.Title, Subtitle: item.Subtitle, Date: b.Released, Have: item.Have == 1})
	}
	return out, nil
}
