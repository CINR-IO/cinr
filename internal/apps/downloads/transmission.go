package downloads

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"sync"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

const sessionHeader = "X-Transmission-Session-Id"

type transmission struct {
	http *outbound.Client
	auth string

	mu      sync.Mutex
	session string
}

func newTransmission(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	a := &transmission{http: c}
	if s.Username != "" {
		a.auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(s.Username+":"+s.Password))
	}
	return a, nil
}

func (a *transmission) call(ctx context.Context, method string, args map[string]any, out any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	req := outbound.Request{Method: "POST", Path: "/transmission/rpc", JSON: map[string]any{"method": method, "arguments": args}}
	// The first request is refused with the session ID to use.
	for range 2 {
		req.Header = http.Header{}
		if a.auth != "" {
			req.Header.Set("Authorization", a.auth)
		}
		if a.session != "" {
			req.Header.Set(sessionHeader, a.session)
		}
		res, err := a.http.Send(ctx, req)
		if err != nil {
			return err
		}
		if res.Status == http.StatusConflict {
			a.session = res.Header.Get(sessionHeader)
			continue
		}
		if res.Status != http.StatusOK {
			return &outbound.StatusError{Code: res.Status}
		}
		var reply struct {
			Result    string          `json:"result"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(res.Body, &reply); err != nil || reply.Result != "success" {
			return errors.New("Transmission rejected the request")
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(reply.Arguments, out)
	}
	return errors.New("Transmission did not accept the session")
}

func (a *transmission) Test(ctx context.Context) (apps.Info, error) {
	var v struct {
		Version string `json:"version"`
	}
	err := a.call(ctx, "session-get", nil, &v)
	return apps.Info{Version: v.Version}, err
}

func (a *transmission) Jobs(ctx context.Context) ([]apps.Job, error) {
	var v struct {
		Torrents []struct {
			Hash     string   `json:"hashString"`
			Name     string   `json:"name"`
			Status   int      `json:"status"`
			Progress float64  `json:"percentDone"`
			Size     int64    `json:"totalSize"`
			Speed    int64    `json:"rateDownload"`
			Dir      string   `json:"downloadDir"`
			Labels   []string `json:"labels"`
			Error    int      `json:"error"`
			Message  string   `json:"errorString"`
		} `json:"torrents"`
	}
	fields := []string{"hashString", "name", "status", "percentDone", "totalSize", "rateDownload", "downloadDir", "labels", "error", "errorString"}
	if err := a.call(ctx, "torrent-get", map[string]any{"fields": fields}, &v); err != nil {
		return nil, err
	}
	out := []apps.Job{}
	for _, t := range v.Torrents {
		job := apps.Job{ID: t.Hash, Name: t.Name, State: apps.Downloading, Progress: t.Progress, Size: t.Size, Speed: t.Speed, Path: path.Join(t.Dir, t.Name)}
		if len(t.Labels) > 0 {
			job.Category = t.Labels[0]
		}
		switch {
		// Error 3 is a local failure. Tracker trouble (1 and 2) passes.
		case t.Error == 3:
			job.State, job.Error = apps.Failed, t.Message
		case t.Status == 1 || t.Status == 2:
			job.State = apps.Processing
		case t.Progress >= 1:
			job.State = apps.Completed
		case t.Status == 0:
			job.State = apps.Paused
		case t.Status == 3:
			job.State = apps.Queued
		}
		out = append(out, job)
	}
	return out, nil
}

func (a *transmission) AddURL(ctx context.Context, link, _, category string) (string, error) {
	args := map[string]any{"filename": link}
	if category != "" {
		args["labels"] = []string{category}
	}
	type torrent struct {
		Hash string `json:"hashString"`
	}
	var v struct {
		Added     *torrent `json:"torrent-added"`
		Duplicate *torrent `json:"torrent-duplicate"`
	}
	if err := a.call(ctx, "torrent-add", args, &v); err != nil {
		return "", err
	}
	switch {
	case v.Added != nil:
		return v.Added.Hash, nil
	case v.Duplicate != nil:
		return v.Duplicate.Hash, nil
	}
	return "", errors.New("Transmission did not accept the torrent")
}

func (a *transmission) command(ctx context.Context, method, id string, args map[string]any) error {
	if err := torrentID(id); err != nil {
		return err
	}
	args["ids"] = []string{id}
	return a.call(ctx, method, args, nil)
}

func (a *transmission) Pause(ctx context.Context, id string) error {
	return a.command(ctx, "torrent-stop", id, map[string]any{})
}

func (a *transmission) Resume(ctx context.Context, id string) error {
	return a.command(ctx, "torrent-start", id, map[string]any{})
}

func (a *transmission) Remove(ctx context.Context, id string) error {
	return a.command(ctx, "torrent-remove", id, map[string]any{"delete-local-data": false})
}
