// Package manage connects the library maintenance tools: Tdarr, Cleanuparr and
// Reclaimerr.
package manage

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

// Kinds lists the apps in this package.
func Kinds() []apps.Kind {
	return []apps.Kind{
		{ID: "tdarr", Name: "Tdarr", Module: "management", Fields: []string{"api_key"}, New: newTdarr},
		{ID: "cleanuparr", Name: "Cleanuparr", Module: "management", Fields: []string{"api_key"}, New: newCleanuparr},
		{ID: "reclaimerr", Name: "Reclaimerr", Module: "management", Fields: []string{"api_key"}, New: newReclaimerr},
	}
}

type client struct {
	http   *outbound.Client
	header http.Header
}

func newClient(s apps.Settings, name, value string) (client, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return client{}, err
	}
	h := http.Header{}
	if s.APIKey != "" {
		h.Set(name, value)
	}
	return client{c, h}, nil
}

func (c client) do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	return c.http.Do(ctx, outbound.Request{Method: method, Path: path, Query: q, JSON: body, Header: c.header}, out)
}

type tdarr struct{ client }

func newTdarr(s apps.Settings) (apps.App, error) {
	c, err := newClient(s, "x-api-key", s.APIKey)
	if err != nil {
		return nil, err
	}
	return &tdarr{c}, nil
}

func (a *tdarr) Test(ctx context.Context) (apps.Info, error) {
	var v struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := a.do(ctx, "GET", "/api/v2/status", nil, nil, &v); err != nil {
		return apps.Info{}, err
	}
	if v.Status == "" {
		return apps.Info{}, errors.New("this does not look like Tdarr")
	}
	return apps.Info{Version: v.Version}, nil
}

func (a *tdarr) Stats(ctx context.Context) ([]apps.Stat, error) {
	var nodes map[string]struct {
		Workers map[string]any `json:"workers"`
	}
	if err := a.do(ctx, "GET", "/api/v2/get-nodes", nil, nil, &nodes); err != nil {
		return nil, err
	}
	workers := 0
	for _, n := range nodes {
		workers += len(n.Workers)
	}
	var s struct {
		Files      float64 `json:"totalFileCount"`
		Transcodes float64 `json:"totalTranscodeCount"`
		Checks     float64 `json:"totalHealthCheckCount"`
		SavedGB    float64 `json:"sizeDiff"`
		Queue1     float64 `json:"table1Count"`
		Queue4     float64 `json:"table4Count"`
		Errors3    float64 `json:"table3Count"`
		Errors6    float64 `json:"table6Count"`
	}
	query := map[string]any{"data": map[string]any{"collection": "StatisticsJSONDB", "mode": "getById", "docID": "statistics"}}
	if err := a.do(ctx, "POST", "/api/v2/cruddb", nil, query, &s); err != nil {
		return nil, err
	}
	return []apps.Stat{
		{Label: "Nodes", Value: float64(len(nodes))},
		{Label: "Active workers", Value: float64(workers)},
		{Label: "Files", Value: s.Files},
		{Label: "Queued", Value: s.Queue1 + s.Queue4},
		{Label: "Errored", Value: s.Errors3 + s.Errors6},
		{Label: "Space saved", Value: s.SavedGB * 1e9, Unit: "bytes"},
	}, nil
}

type cleanuparr struct{ client }

func newCleanuparr(s apps.Settings) (apps.App, error) {
	c, err := newClient(s, "X-Api-Key", s.APIKey)
	if err != nil {
		return nil, err
	}
	return &cleanuparr{c}, nil
}

func (a *cleanuparr) Test(ctx context.Context) (apps.Info, error) {
	var v struct {
		Application struct {
			Version string `json:"version"`
		} `json:"application"`
	}
	if err := a.do(ctx, "GET", "/api/status", nil, nil, &v); err != nil {
		return apps.Info{}, err
	}
	if v.Application.Version == "" {
		return apps.Info{}, errors.New("this does not look like Cleanuparr")
	}
	return apps.Info{Version: v.Application.Version}, nil
}

// The jobs Cleanuparr lets a person trigger. Seeker is not one of them.
var cleanupJobs = []string{"QueueCleaner", "MalwareBlocker", "DownloadCleaner", "BlacklistSynchronizer", "CustomFormatScoreSyncer"}

func (a *cleanuparr) Actions(ctx context.Context) ([]apps.Action, error) {
	var jobs []struct {
		Name string `json:"name"`
		Type string `json:"jobType"`
	}
	if err := a.do(ctx, "GET", "/api/jobs", nil, nil, &jobs); err != nil {
		return nil, err
	}
	out := []apps.Action{}
	for _, j := range jobs {
		if slices.Contains(cleanupJobs, j.Type) {
			out = append(out, apps.Action{ID: j.Type, Name: "Run " + j.Name})
		}
	}
	return out, nil
}

func (a *cleanuparr) Run(ctx context.Context, id string) error {
	if !slices.Contains(cleanupJobs, id) {
		return apps.Invalid("action")
	}
	return a.do(ctx, "POST", "/api/jobs/"+id+"/trigger", nil, nil, nil)
}

type reclaimerr struct{ client }

func newReclaimerr(s apps.Settings) (apps.App, error) {
	c, err := newClient(s, "Authorization", "Bearer "+s.APIKey)
	if err != nil {
		return nil, err
	}
	return &reclaimerr{c}, nil
}

func (a *reclaimerr) Test(ctx context.Context) (apps.Info, error) {
	var v apps.Info
	if err := a.do(ctx, "GET", "/api/v1/system", nil, nil, &v); err != nil {
		return v, err
	}
	if v.Version == "" {
		return v, errors.New("this does not look like Reclaimerr")
	}
	return v, nil
}

func (a *reclaimerr) Stats(ctx context.Context) ([]apps.Stat, error) {
	var s struct {
		Candidates  float64 `json:"candidates_total"`
		Reclaimable float64 `json:"reclaimable_bytes"`
		Reclaimed   float64 `json:"reclaimed_bytes_total"`
		Pending     float64 `json:"pending_delete_requests"`
	}
	if err := a.do(ctx, "GET", "/api/v1/stats", nil, nil, &s); err != nil {
		return nil, err
	}
	return []apps.Stat{
		{Label: "Candidates", Value: s.Candidates},
		{Label: "Reclaimable", Value: s.Reclaimable, Unit: "bytes"},
		{Label: "Reclaimed", Value: s.Reclaimed, Unit: "bytes"},
		{Label: "Delete requests", Value: s.Pending},
	}, nil
}

// Actions offers Reclaimerr's tasks, leaving out any that delete files. Deleting
// stays a decision made in Reclaimerr itself.
func (a *reclaimerr) Actions(ctx context.Context) ([]apps.Action, error) {
	var v struct {
		Items []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			CanRun bool   `json:"can_run"`
		} `json:"items"`
	}
	if err := a.do(ctx, "GET", "/api/v1/tasks", nil, nil, &v); err != nil {
		return nil, err
	}
	out := []apps.Action{}
	for _, t := range v.Items {
		if t.CanRun && slices.Contains(reclaimTasks, t.ID) {
			out = append(out, apps.Action{ID: t.ID, Name: t.Name})
		}
	}
	return out, nil
}

// The scans and syncs, listed by name so that a new task is not offered until
// someone has looked at it.
var reclaimTasks = []string{
	"sync_media", "resync_media", "sync_media_libraries", "sync_linked_data",
	"scan_cleanup_candidates", "scan_upgrade_leftovers", "refresh_playback_history",
	"backup_database",
}

func (a *reclaimerr) Run(ctx context.Context, id string) error {
	if !slices.Contains(reclaimTasks, id) {
		return apps.Invalid("action")
	}
	return a.do(ctx, "POST", "/api/v1/tasks/"+id+"/run", nil, nil, nil)
}
