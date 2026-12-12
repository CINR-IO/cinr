package downloads

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

type nzbget struct {
	http *outbound.Client
	auth string
}

func newNZBGet(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &nzbget{c, "Basic " + base64.StdEncoding.EncodeToString([]byte(s.Username+":"+s.Password))}, nil
}

func (a *nzbget) call(ctx context.Context, method string, out any, params ...any) error {
	if params == nil {
		params = []any{}
	}
	var res struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	req := outbound.Request{Method: "POST", Path: "/jsonrpc", Header: http.Header{"Authorization": {a.auth}}, JSON: map[string]any{"method": method, "params": params}}
	if err := a.http.Do(ctx, req, &res); err != nil {
		return err
	}
	if len(res.Error) > 0 && string(res.Error) != "null" {
		return errors.New("NZBGet rejected the request")
	}
	return json.Unmarshal(res.Result, out)
}

func (a *nzbget) Test(ctx context.Context) (apps.Info, error) {
	var version string
	err := a.call(ctx, "version", &version)
	return apps.Info{Version: version}, err
}

func (a *nzbget) Jobs(ctx context.Context) ([]apps.Job, error) {
	var groups []struct {
		ID        int    `json:"NZBID"`
		Name      string `json:"NZBName"`
		Status    string
		Category  string
		SizeMB    int64 `json:"FileSizeMB"`
		Remaining int64 `json:"RemainingSizeMB"`
		DestDir   string
	}
	if err := a.call(ctx, "listgroups", &groups, 0); err != nil {
		return nil, err
	}
	var history []struct {
		ID       int `json:"NZBID"`
		Name     string
		Status   string
		Category string
		SizeMB   int64 `json:"FileSizeMB"`
		DestDir  string
		FinalDir string
	}
	if err := a.call(ctx, "history", &history, false); err != nil {
		return nil, err
	}
	out := []apps.Job{}
	for _, g := range groups {
		state := apps.Processing
		switch g.Status {
		case "DOWNLOADING", "FETCHING":
			state = apps.Downloading
		case "PAUSED":
			state = apps.Paused
		case "QUEUED":
			state = apps.Queued
		}
		progress := 0.0
		if g.SizeMB > 0 {
			progress = 1 - float64(g.Remaining)/float64(g.SizeMB)
		}
		out = append(out, apps.Job{ID: strconv.Itoa(g.ID), Name: g.Name, State: state, Progress: progress, Size: g.SizeMB << 20, Category: g.Category})
	}
	for _, h := range history {
		job := apps.Job{ID: strconv.Itoa(h.ID), Name: h.Name, State: apps.Failed, Progress: 1, Size: h.SizeMB << 20, Category: h.Category, Path: h.FinalDir}
		if job.Path == "" {
			job.Path = h.DestDir
		}
		// A script warning still leaves usable files.
		if strings.HasPrefix(h.Status, "SUCCESS") || h.Status == "WARNING/SCRIPT" {
			job.State = apps.Completed
		} else {
			job.Error = h.Status
		}
		out = append(out, job)
	}
	return out, nil
}

func (a *nzbget) AddURL(ctx context.Context, link, name, category string) (string, error) {
	filename := ""
	if name != "" {
		filename = name + ".nzb"
	}
	var id int
	// Filename, content or URL, category, priority, add to top, paused, and
	// the three duplicate settings.
	if err := a.call(ctx, "append", &id, filename, link, category, 0, false, false, "", 0, "SCORE"); err != nil {
		return "", err
	}
	if id <= 0 {
		return "", errors.New("NZBGet could not add the download")
	}
	return strconv.Itoa(id), nil
}

func (a *nzbget) edit(ctx context.Context, command, id string) error {
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return apps.Invalid("job ID")
	}
	var ok bool
	if err := a.call(ctx, "editqueue", &ok, command, "", []int{n}); err != nil {
		return err
	}
	if !ok {
		return errors.New("NZBGet could not change that download")
	}
	return nil
}

func (a *nzbget) Pause(ctx context.Context, id string) error {
	return a.edit(ctx, "GroupPause", id)
}

func (a *nzbget) Resume(ctx context.Context, id string) error {
	return a.edit(ctx, "GroupResume", id)
}

func (a *nzbget) Remove(ctx context.Context, id string) error {
	if err := a.edit(ctx, "GroupDelete", id); err != nil {
		return a.edit(ctx, "HistoryDelete", id)
	}
	return nil
}

func (a *nzbget) NewsServers(ctx context.Context) ([]apps.NewsServer, error) {
	var options []struct{ Name, Value string }
	if err := a.call(ctx, "config", &options); err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, o := range options {
		if strings.HasPrefix(o.Name, "Server") {
			values[o.Name] = o.Value
		}
	}
	number := func(key string) int { n, _ := strconv.Atoi(values[key]); return n }
	out := []apps.NewsServer{}
	for i := 1; ; i++ {
		prefix := "Server" + strconv.Itoa(i) + "."
		host := values[prefix+"Host"]
		if host == "" {
			return out, nil
		}
		name := values[prefix+"Name"]
		if name == "" {
			name = host
		}
		out = append(out, apps.NewsServer{Name: name, Host: host, Port: number(prefix + "Port"), TLS: values[prefix+"Encryption"] == "yes", Connections: number(prefix + "Connections"), Priority: number(prefix + "Level"), Enabled: values[prefix+"Active"] != "no"})
	}
}

func (a *nzbget) Stats(ctx context.Context) ([]apps.Stat, error) {
	var s struct {
		Speed     float64 `json:"DownloadRate"`
		Remaining float64 `json:"RemainingSizeMB"`
		Free      float64 `json:"FreeDiskSpaceMB"`
	}
	if err := a.call(ctx, "status", &s); err != nil {
		return nil, err
	}
	return []apps.Stat{
		{Label: "Speed", Value: s.Speed, Unit: "bytes/s"},
		{Label: "Remaining", Value: s.Remaining * (1 << 20), Unit: "bytes"},
		{Label: "Free space", Value: s.Free * (1 << 20), Unit: "bytes"},
	}, nil
}
