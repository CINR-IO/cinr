package downloads

import (
	"context"
	"net/http"
	"strconv"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/outbound"
)

type prowlarr struct {
	http *outbound.Client
	key  string
}

func newProwlarr(s apps.Settings) (apps.App, error) {
	c, err := outbound.New(s.URL)
	if err != nil {
		return nil, err
	}
	return &prowlarr{c, s.APIKey}, nil
}

func (a *prowlarr) get(ctx context.Context, path string, out any) error {
	return a.http.Do(ctx, outbound.Request{Path: "/api/v1" + path, Header: http.Header{"X-Api-Key": {a.key}}}, out)
}

func (a *prowlarr) Test(ctx context.Context) (apps.Info, error) {
	var v apps.Info
	err := a.get(ctx, "/system/status", &v)
	return v, err
}

// Library lists the indexers.
func (a *prowlarr) Library(ctx context.Context) ([]apps.Item, error) {
	var indexers []struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Enabled  bool   `json:"enable"`
		Protocol string `json:"protocol"`
	}
	if err := a.get(ctx, "/indexer", &indexers); err != nil {
		return nil, err
	}
	out := []apps.Item{}
	for _, i := range indexers {
		out = append(out, apps.Item{ID: strconv.Itoa(i.ID), Title: i.Name, Subtitle: i.Protocol, Monitored: i.Enabled})
	}
	return out, nil
}

func (a *prowlarr) Stats(ctx context.Context) ([]apps.Stat, error) {
	var v struct {
		Indexers []struct {
			Queries float64 `json:"numberOfQueries"`
			Grabs   float64 `json:"numberOfGrabs"`
			Failed  float64 `json:"numberOfFailedQueries"`
		} `json:"indexers"`
	}
	if err := a.get(ctx, "/indexerstats", &v); err != nil {
		return nil, err
	}
	var queries, grabs, failed float64
	for _, i := range v.Indexers {
		queries, grabs, failed = queries+i.Queries, grabs+i.Grabs, failed+i.Failed
	}
	return []apps.Stat{{Label: "Indexers", Value: float64(len(v.Indexers))}, {Label: "Queries", Value: queries}, {Label: "Grabs", Value: grabs}, {Label: "Failed queries", Value: failed}}, nil
}
