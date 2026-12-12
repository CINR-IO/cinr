package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

// deluge uses the web interface's JSON-RPC.
type deluge struct {
	http     *outbound.Client
	password string
}

func newDeluge(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &deluge{c, s.Password}, nil
}

func (a *deluge) rpc(ctx context.Context, method string, out any, params ...any) error {
	if params == nil {
		params = []any{}
	}
	var reply struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	req := outbound.Request{Method: "POST", Path: "/json", JSON: map[string]any{"id": 1, "method": method, "params": params}}
	if err := a.http.Do(ctx, req, &reply); err != nil {
		return err
	}
	if len(reply.Error) > 0 && string(reply.Error) != "null" {
		return errors.New("Deluge rejected the request")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(reply.Result, out)
}

// call signs in and checks the web interface has a daemon before calling.
func (a *deluge) call(ctx context.Context, method string, out any, params ...any) error {
	var ok bool
	if err := a.rpc(ctx, "auth.login", &ok, a.password); err != nil {
		return err
	}
	if !ok {
		return errors.New("Deluge login failed")
	}
	if err := a.rpc(ctx, "web.connected", &ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("connect the Deluge web interface to its daemon")
	}
	return a.rpc(ctx, method, out, params...)
}

func (a *deluge) Test(ctx context.Context) (apps.Info, error) {
	var version string
	err := a.call(ctx, "daemon.get_version", &version)
	return apps.Info{Version: version}, err
}

func (a *deluge) Jobs(ctx context.Context) ([]apps.Job, error) {
	var v struct {
		Torrents map[string]struct {
			Name     string  `json:"name"`
			State    string  `json:"state"`
			Progress float64 `json:"progress"`
			Size     int64   `json:"total_size"`
			Speed    float64 `json:"download_payload_rate"`
			Label    string  `json:"label"`
			Dir      string  `json:"save_path"`
		} `json:"torrents"`
	}
	keys := []string{"name", "state", "progress", "total_size", "download_payload_rate", "label", "save_path"}
	if err := a.call(ctx, "web.update_ui", &v, keys, map[string]any{}); err != nil {
		return nil, err
	}
	out := []apps.Job{}
	for hash, t := range v.Torrents {
		job := apps.Job{ID: hash, Name: t.Name, State: apps.Downloading, Progress: t.Progress / 100, Size: t.Size, Speed: int64(t.Speed), Category: t.Label, Path: path.Join(t.Dir, t.Name)}
		switch {
		case t.State == "Error":
			job.State = apps.Failed
		case t.State == "Checking" || t.State == "Moving":
			job.State = apps.Processing
		case t.Progress >= 100:
			job.State = apps.Completed
		case t.State == "Paused":
			job.State = apps.Paused
		case t.State == "Queued":
			job.State = apps.Queued
		}
		out = append(out, job)
	}
	return out, nil
}

// AddURL ignores category, which needs Deluge's optional Label plugin.
func (a *deluge) AddURL(ctx context.Context, link, _, _ string) (string, error) {
	method := "core.add_torrent_url"
	if strings.HasPrefix(link, "magnet:") {
		method = "core.add_torrent_magnet"
	}
	var hash string
	if err := a.call(ctx, method, &hash, link, map[string]any{}); err != nil {
		return "", err
	}
	if hash == "" {
		return "", errors.New("Deluge did not accept the torrent")
	}
	return hash, nil
}

func (a *deluge) command(ctx context.Context, method, id string, extra ...any) error {
	if err := torrentID(id); err != nil {
		return err
	}
	return a.call(ctx, method, nil, append([]any{id}, extra...)...)
}

func (a *deluge) Pause(ctx context.Context, id string) error {
	return a.command(ctx, "core.pause_torrent", id)
}

func (a *deluge) Resume(ctx context.Context, id string) error {
	return a.command(ctx, "core.resume_torrent", id)
}

func (a *deluge) Remove(ctx context.Context, id string) error {
	return a.command(ctx, "core.remove_torrent", id, false)
}
