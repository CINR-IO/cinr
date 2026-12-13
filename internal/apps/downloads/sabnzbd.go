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

type sabnzbd struct {
	http *outbound.Client
	key  string
}

func newSABnzbd(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &sabnzbd{c, s.APIKey}, nil
}

func (a *sabnzbd) call(ctx context.Context, mode string, v url.Values, out any) error {
	if v == nil {
		v = url.Values{}
	}
	v.Set("mode", mode)
	v.Set("apikey", a.key)
	v.Set("output", "json")
	res, err := a.http.Send(ctx, outbound.Request{Method: "POST", Path: "/api", Form: v})
	if err != nil {
		return err
	}
	// SABnzbd answers to IP addresses and to names on its list, which does not
	// usually hold a container's name.
	if res.Status == http.StatusForbidden && strings.Contains(string(res.Body), "Hostname verification failed") {
		return errors.New("SABnzbd does not accept this address: add the name to host_whitelist in SABnzbd under Config, Special, or use its IP address")
	}
	if res.Status < 200 || res.Status > 299 {
		return &outbound.StatusError{Code: res.Status}
	}
	var raw json.RawMessage
	if err := json.Unmarshal(res.Body, &raw); err != nil {
		return errors.New("the service sent an unexpected response; check the address")
	}
	var status struct {
		Status *bool  `json:"status"`
		Error  string `json:"error"`
	}
	if json.Unmarshal(raw, &status) == nil && status.Status != nil && !*status.Status {
		return errors.New("SABnzbd rejected the request")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (a *sabnzbd) Test(ctx context.Context) (apps.Info, error) {
	// version answers without a key, so ask for the queue to check it too.
	var queue struct {
		Queue struct {
			Version string `json:"version"`
		} `json:"queue"`
	}
	if err := a.call(ctx, "queue", url.Values{"limit": {"1"}}, &queue); err != nil {
		return apps.Info{}, err
	}
	if queue.Queue.Version == "" {
		return apps.Info{}, errors.New("this does not look like SABnzbd")
	}
	return apps.Info{Version: queue.Queue.Version}, nil
}

type sabQueue struct {
	Queue struct {
		Speed     flexible `json:"kbpersec"`
		Remaining flexible `json:"mbleft"`
		Free      flexible `json:"diskspace1"`
		Slots     []struct {
			ID         string   `json:"nzo_id"`
			Name       string   `json:"filename"`
			Status     string   `json:"status"`
			Category   string   `json:"cat"`
			Percentage flexible `json:"percentage"`
			Size       flexible `json:"mb"`
		} `json:"slots"`
	} `json:"queue"`
}

func (a *sabnzbd) Jobs(ctx context.Context) ([]apps.Job, error) {
	var q sabQueue
	if err := a.call(ctx, "queue", url.Values{"limit": {"1000"}}, &q); err != nil {
		return nil, err
	}
	var h struct {
		History struct {
			Slots []struct {
				ID       string   `json:"nzo_id"`
				Name     string   `json:"name"`
				Status   string   `json:"status"`
				Path     string   `json:"storage"`
				Category string   `json:"category"`
				Failure  string   `json:"fail_message"`
				Bytes    flexible `json:"bytes"`
			} `json:"slots"`
		} `json:"history"`
	}
	if err := a.call(ctx, "history", url.Values{"limit": {"1000"}}, &h); err != nil {
		return nil, err
	}
	out := []apps.Job{}
	for _, s := range q.Queue.Slots {
		state := apps.Downloading
		switch s.Status {
		case "Paused":
			state = apps.Paused
		case "Queued":
			state = apps.Queued
		}
		job := apps.Job{ID: s.ID, Name: s.Name, State: state, Progress: float64(s.Percentage) / 100, Size: int64(float64(s.Size) * 1024 * 1024), Category: s.Category}
		if s.Status == "Downloading" {
			job.Speed = int64(float64(q.Queue.Speed) * 1024)
		}
		out = append(out, job)
	}
	for _, s := range h.History.Slots {
		state := apps.Processing
		switch s.Status {
		case "Completed":
			state = apps.Completed
		case "Failed":
			state = apps.Failed
		}
		out = append(out, apps.Job{ID: s.ID, Name: s.Name, State: state, Progress: 1, Size: int64(s.Bytes), Category: s.Category, Path: s.Path, Error: s.Failure})
	}
	return out, nil
}

func (a *sabnzbd) AddURL(ctx context.Context, link, name, category string) (string, error) {
	var v struct {
		IDs []string `json:"nzo_ids"`
	}
	params := url.Values{"name": {link}}
	if name != "" {
		params.Set("nzbname", name)
	}
	if category != "" {
		params.Set("cat", category)
	}
	if err := a.call(ctx, "addurl", params, &v); err != nil {
		return "", err
	}
	if len(v.IDs) != 1 {
		return "", errors.New("SABnzbd did not return a job ID")
	}
	return v.IDs[0], nil
}

// sabID keeps "all" and similar keywords out of queue commands.
func sabID(id string) error {
	if !strings.HasPrefix(id, "SABnzbd_nzo_") || strings.ContainsAny(id, ", ") {
		return apps.Invalid("job ID")
	}
	return nil
}

func (a *sabnzbd) queueCommand(ctx context.Context, name, id string) error {
	if err := sabID(id); err != nil {
		return err
	}
	return a.call(ctx, "queue", url.Values{"name": {name}, "value": {id}}, nil)
}

func (a *sabnzbd) Pause(ctx context.Context, id string) error {
	return a.queueCommand(ctx, "pause", id)
}

func (a *sabnzbd) Resume(ctx context.Context, id string) error {
	return a.queueCommand(ctx, "resume", id)
}

func (a *sabnzbd) Remove(ctx context.Context, id string) error {
	if err := sabID(id); err != nil {
		return err
	}
	var removed struct {
		IDs []string `json:"nzo_ids"`
	}
	if err := a.call(ctx, "queue", url.Values{"name": {"delete"}, "value": {id}}, &removed); err == nil && len(removed.IDs) > 0 {
		return nil
	}
	return a.call(ctx, "history", url.Values{"name": {"delete"}, "value": {id}}, nil)
}

func (a *sabnzbd) NewsServers(ctx context.Context) ([]apps.NewsServer, error) {
	var v struct {
		Config struct {
			Servers []struct {
				Name        string   `json:"name"`
				Display     string   `json:"displayname"`
				Host        string   `json:"host"`
				Port        flexible `json:"port"`
				SSL         flexible `json:"ssl"`
				Connections flexible `json:"connections"`
				Priority    flexible `json:"priority"`
				Enabled     flexible `json:"enable"`
			} `json:"servers"`
		} `json:"config"`
	}
	if err := a.call(ctx, "get_config", url.Values{"section": {"servers"}}, &v); err != nil {
		return nil, err
	}
	out := []apps.NewsServer{}
	for _, s := range v.Config.Servers {
		name := s.Display
		if name == "" {
			name = s.Name
		}
		out = append(out, apps.NewsServer{Name: name, Host: s.Host, Port: int(s.Port), TLS: s.SSL != 0, Connections: int(s.Connections), Priority: int(s.Priority), Enabled: s.Enabled != 0})
	}
	return out, nil
}

func (a *sabnzbd) Stats(ctx context.Context) ([]apps.Stat, error) {
	var q sabQueue
	if err := a.call(ctx, "queue", nil, &q); err != nil {
		return nil, err
	}
	return []apps.Stat{
		{Label: "Speed", Value: float64(q.Queue.Speed) * 1024, Unit: "bytes/s"},
		{Label: "Queued", Value: float64(len(q.Queue.Slots))},
		{Label: "Remaining", Value: float64(q.Queue.Remaining) * 1024 * 1024, Unit: "bytes"},
		{Label: "Free space", Value: float64(q.Queue.Free) * 1024 * 1024 * 1024, Unit: "bytes"},
	}, nil
}
