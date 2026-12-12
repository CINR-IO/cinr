// Package comics connects Kapowarr and Mylar3.
package comics

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

// Kinds lists the apps in this package.
func Kinds() []apps.Kind {
	return []apps.Kind{
		{ID: "kapowarr", Name: "Kapowarr", Module: "comics", Fields: []string{"api_key"}, New: newKapowarr},
		{ID: "mylar", Name: "Mylar3", Module: "comics", Fields: []string{"api_key"}, New: newMylar},
	}
}

func number(id string) (int, error) {
	n, err := strconv.Atoi(id)
	if err != nil || n < 1 {
		return 0, apps.Invalid("ID")
	}
	return n, nil
}

type kapowarr struct {
	http *outbound.Client
	key  string
}

func newKapowarr(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &kapowarr{c, s.APIKey}, nil
}

func (a *kapowarr) do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("api_key", a.key)
	var reply struct {
		Error  *string         `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	if err := a.http.Do(ctx, outbound.Request{Method: method, Path: "/api" + path, Query: q, JSON: body}, &reply); err != nil {
		return err
	}
	if reply.Error != nil {
		return errors.New("Kapowarr rejected the request")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(reply.Result, out)
}

func (a *kapowarr) Test(ctx context.Context) (apps.Info, error) {
	var v apps.Info
	err := a.do(ctx, "GET", "/system/about", nil, nil, &v)
	return v, err
}

type volume struct {
	ID         int    `json:"id"`
	ComicVine  int    `json:"comicvine_id"`
	Title      string `json:"title"`
	Year       int    `json:"year"`
	Publisher  string `json:"publisher"`
	Monitored  bool   `json:"monitored"`
	Issues     int    `json:"issue_count"`
	Downloaded int    `json:"issues_downloaded"`
	Added      *int   `json:"already_added"`
}

func (a *kapowarr) volumes(ctx context.Context, path string, q url.Values) ([]apps.Item, error) {
	var volumes []volume
	if err := a.do(ctx, "GET", path, q, nil, &volumes); err != nil {
		return nil, err
	}
	out := []apps.Item{}
	for _, v := range volumes {
		item := apps.Item{ExternalID: strconv.Itoa(v.ComicVine), Title: v.Title, Year: v.Year, Subtitle: v.Publisher, Monitored: v.Monitored, Have: v.Downloaded, Total: v.Issues}
		if v.ID > 0 {
			item.ID = strconv.Itoa(v.ID)
		} else if v.Added != nil {
			item.ID = strconv.Itoa(*v.Added)
		}
		out = append(out, item)
	}
	return out, nil
}

func (a *kapowarr) Library(ctx context.Context) ([]apps.Item, error) {
	return a.volumes(ctx, "/volumes", nil)
}

func (a *kapowarr) Lookup(ctx context.Context, term string) ([]apps.Item, error) {
	return a.volumes(ctx, "/volumes/search", url.Values{"query": {term}})
}

func (a *kapowarr) Options(ctx context.Context) (apps.Options, error) {
	out := apps.Options{Profiles: []apps.Choice{}, RootFolders: []apps.Choice{}}
	var folders []struct {
		ID     int    `json:"id"`
		Folder string `json:"folder"`
	}
	if err := a.do(ctx, "GET", "/rootfolder", nil, nil, &folders); err != nil {
		return out, err
	}
	for _, f := range folders {
		out.RootFolders = append(out.RootFolders, apps.Choice{ID: strconv.Itoa(f.ID), Name: f.Folder})
	}
	return out, nil
}

func (a *kapowarr) Add(ctx context.Context, r apps.AddRequest) error {
	comic, err := number(r.ExternalID)
	if err != nil {
		return err
	}
	folder, err := number(r.RootFolder)
	if err != nil {
		return errors.New("choose a root folder")
	}
	return a.do(ctx, "POST", "/volumes", nil, map[string]any{"comicvine_id": comic, "root_folder_id": folder, "monitor": r.Monitored, "auto_search": r.Search}, nil)
}

func (a *kapowarr) SetMonitored(ctx context.Context, id string, monitored bool) error {
	n, err := number(id)
	if err != nil {
		return err
	}
	return a.do(ctx, "PUT", "/volumes/"+strconv.Itoa(n), nil, map[string]any{"monitored": monitored}, nil)
}

func (a *kapowarr) SearchNow(ctx context.Context, id string) error {
	n, err := number(id)
	if err != nil {
		return err
	}
	return a.do(ctx, "POST", "/system/tasks", nil, map[string]any{"cmd": "auto_search", "volume_id": n}, nil)
}

func (a *kapowarr) Jobs(ctx context.Context) ([]apps.Job, error) {
	var queue []struct {
		ID       int     `json:"id"`
		Title    string  `json:"title"`
		Status   string  `json:"status"`
		Progress float64 `json:"progress"`
		Size     float64 `json:"size"`
		Speed    float64 `json:"speed"`
	}
	if err := a.do(ctx, "GET", "/activity/queue", nil, nil, &queue); err != nil {
		return nil, err
	}
	out := []apps.Job{}
	for _, q := range queue {
		state := apps.Processing
		switch q.Status {
		case "queued", "paused", "downloading", "failed":
			state = q.Status
		}
		out = append(out, apps.Job{ID: strconv.Itoa(q.ID), Name: q.Title, State: state, Progress: q.Progress / 100, Size: max(0, int64(q.Size)), Speed: int64(q.Speed)})
	}
	return out, nil
}

type mylar struct {
	http *outbound.Client
	key  string
}

func newMylar(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &mylar{c, s.APIKey}, nil
}

// call runs one command. Most answers are wrapped in {success, data}, but a
// few return the data alone.
func (a *mylar) call(ctx context.Context, cmd string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("cmd", cmd)
	q.Set("apikey", a.key)
	res, err := a.http.Send(ctx, outbound.Request{Path: "/api", Query: q})
	if err != nil {
		return err
	}
	if res.Status != 200 {
		return &outbound.StatusError{Code: res.Status}
	}
	var wrapped struct {
		Success *bool           `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	data := json.RawMessage(res.Body)
	if json.Unmarshal(res.Body, &wrapped) == nil && wrapped.Success != nil {
		if !*wrapped.Success {
			return errors.New("Mylar rejected the request; check the API key")
		}
		data = wrapped.Data
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("Mylar sent an unexpected response")
	}
	return nil
}

func (a *mylar) Test(ctx context.Context) (apps.Info, error) {
	var v struct {
		Current string `json:"current_version"`
	}
	err := a.call(ctx, "getVersion", nil, &v)
	return apps.Info{Version: v.Current}, err
}

func (a *mylar) Library(ctx context.Context) ([]apps.Item, error) {
	var comics []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Year      string `json:"year"`
		Publisher string `json:"publisher"`
		Status    string `json:"status"`
		Total     int    `json:"totalIssues"`
	}
	if err := a.call(ctx, "getIndex", nil, &comics); err != nil {
		return nil, err
	}
	out := []apps.Item{}
	for _, c := range comics {
		year, _ := strconv.Atoi(c.Year)
		out = append(out, apps.Item{ID: c.ID, ExternalID: c.ID, Title: c.Name, Year: year, Subtitle: c.Publisher, Monitored: c.Status != "Paused", Total: c.Total})
	}
	return out, nil
}

// comicID accepts ComicVine IDs, with or without their "4050-" prefix.
func comicID(id string) error {
	if id == "" || strings.Trim(id, "0123456789-") != "" {
		return apps.Invalid("comic ID")
	}
	return nil
}

func (a *mylar) SetMonitored(ctx context.Context, id string, monitored bool) error {
	if err := comicID(id); err != nil {
		return err
	}
	cmd := "pauseComic"
	if monitored {
		cmd = "resumeComic"
	}
	return a.call(ctx, cmd, url.Values{"id": {id}}, nil)
}

// Actions covers the search, which Mylar only runs across everything.
func (a *mylar) Actions(context.Context) ([]apps.Action, error) {
	return []apps.Action{{ID: "forceSearch", Name: "Search for wanted issues"}}, nil
}

func (a *mylar) Run(ctx context.Context, id string) error {
	if id != "forceSearch" {
		return apps.Invalid("action")
	}
	return a.call(ctx, "forceSearch", nil, nil)
}
