package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

type qbittorrent struct {
	http *outbound.Client
	s    apps.Settings
}

func newQBittorrent(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &qbittorrent{c, s}, nil
}

func (a *qbittorrent) header() http.Header {
	h := http.Header{"Referer": {a.http.Base()}}
	if a.s.APIKey != "" {
		h.Set("Authorization", "Bearer "+a.s.APIKey)
	}
	return h
}

// login is skipped when an API key is set. Older releases answer "Ok." and
// newer ones an empty 204.
func (a *qbittorrent) login(ctx context.Context) error {
	if a.s.APIKey != "" {
		return nil
	}
	res, err := a.http.Send(ctx, outbound.Request{Method: "POST", Path: "/api/v2/auth/login", Header: a.header(), Form: url.Values{"username": {a.s.Username}, "password": {a.s.Password}}})
	if err != nil {
		return err
	}
	if res.Status < 200 || res.Status > 299 || strings.TrimSpace(string(res.Body)) == "Fails." {
		return errors.New("qBittorrent login failed")
	}
	return nil
}

func (a *qbittorrent) send(ctx context.Context, path string, v url.Values) (*outbound.Response, error) {
	if err := a.login(ctx); err != nil {
		return nil, err
	}
	if v == nil {
		v = url.Values{}
	}
	return a.http.Send(ctx, outbound.Request{Method: "POST", Path: "/api/v2" + path, Header: a.header(), Form: v})
}

func (a *qbittorrent) call(ctx context.Context, path string, v url.Values, out any) error {
	res, err := a.send(ctx, path, v)
	if err != nil {
		return err
	}
	if res.Status < 200 || res.Status > 299 {
		return &outbound.StatusError{Code: res.Status}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(res.Body, out)
}

func (a *qbittorrent) Test(ctx context.Context) (apps.Info, error) {
	res, err := a.send(ctx, "/app/version", nil)
	if err != nil {
		return apps.Info{}, err
	}
	if res.Status != http.StatusOK {
		return apps.Info{}, &outbound.StatusError{Code: res.Status}
	}
	return apps.Info{Version: strings.TrimSpace(string(res.Body))}, nil
}

func (a *qbittorrent) Jobs(ctx context.Context) ([]apps.Job, error) {
	var torrents []struct {
		Hash     string  `json:"hash"`
		Name     string  `json:"name"`
		State    string  `json:"state"`
		Category string  `json:"category"`
		Progress float64 `json:"progress"`
		Size     int64   `json:"size"`
		Speed    int64   `json:"dlspeed"`
		Path     string  `json:"content_path"`
	}
	if err := a.call(ctx, "/torrents/info", nil, &torrents); err != nil {
		return nil, err
	}
	out := []apps.Job{}
	for _, t := range torrents {
		state := apps.Downloading
		switch {
		case t.State == "error" || t.State == "missingFiles":
			state = apps.Failed
		case strings.HasPrefix(t.State, "checking") || t.State == "moving":
			state = apps.Processing
		case t.Progress >= 1:
			state = apps.Completed
		case t.State == "pausedDL" || t.State == "stoppedDL":
			state = apps.Paused
		case t.State == "queuedDL":
			state = apps.Queued
		}
		out = append(out, apps.Job{ID: t.Hash, Name: t.Name, State: state, Progress: t.Progress, Size: t.Size, Speed: t.Speed, Category: t.Category, Path: t.Path})
	}
	return out, nil
}

func (a *qbittorrent) AddURL(ctx context.Context, link, name, category string) (string, error) {
	v := url.Values{"urls": {link}, "tags": {"cinr"}}
	if name != "" {
		v.Set("rename", name)
	}
	if category != "" {
		v.Set("category", category)
	}
	res, err := a.send(ctx, "/torrents/add", v)
	if err != nil {
		return "", err
	}
	rejected := errors.New("qBittorrent did not accept the torrent")
	if res.Status < 200 || res.Status > 299 || strings.TrimSpace(string(res.Body)) == "Fails." {
		return "", rejected
	}
	var added struct {
		IDs []string `json:"added_torrent_ids"`
	}
	if json.Unmarshal(res.Body, &added) == nil && len(added.IDs) == 1 {
		return added.IDs[0], nil
	}
	return "", nil
}

// command uses the current name, and falls back to the name before 5.0.
func (a *qbittorrent) command(ctx context.Context, id, current, old string) error {
	if err := torrentID(id); err != nil {
		return err
	}
	v := url.Values{"hashes": {id}}
	res, err := a.send(ctx, "/torrents/"+current, v)
	if err != nil {
		return err
	}
	if res.Status == http.StatusNotFound {
		return a.call(ctx, "/torrents/"+old, v, nil)
	}
	if res.Status < 200 || res.Status > 299 {
		return &outbound.StatusError{Code: res.Status}
	}
	return nil
}

func (a *qbittorrent) Pause(ctx context.Context, id string) error {
	return a.command(ctx, id, "stop", "pause")
}

func (a *qbittorrent) Resume(ctx context.Context, id string) error {
	return a.command(ctx, id, "start", "resume")
}

func (a *qbittorrent) Remove(ctx context.Context, id string) error {
	if err := torrentID(id); err != nil {
		return err
	}
	return a.call(ctx, "/torrents/delete", url.Values{"hashes": {id}, "deleteFiles": {"false"}}, nil)
}

func (a *qbittorrent) Stats(ctx context.Context) ([]apps.Stat, error) {
	var info struct {
		Down float64 `json:"dl_info_speed"`
		Up   float64 `json:"up_info_speed"`
	}
	if err := a.call(ctx, "/transfer/info", nil, &info); err != nil {
		return nil, err
	}
	return []apps.Stat{
		{Label: "Download speed", Value: info.Down, Unit: "bytes/s"},
		{Label: "Upload speed", Value: info.Up, Unit: "bytes/s"},
	}, nil
}
