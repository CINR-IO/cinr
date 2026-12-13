package arr

import (
	"strings"
	"testing"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/apps/apptest"
)

func TestSeasonsEpisodesAndFiles(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/v3/series/1":        `{"overview":"A show","path":"/tv/Show","statistics":{"sizeOnDisk":500}}`,
		"GET /api/v3/episode":         `[{"id":7,"seasonNumber":2,"episodeNumber":1,"title":"Pilot","airDateUtc":"2026-01-02T20:00:00Z","monitored":true,"hasFile":true,"episodeFile":{"relativePath":"S02/e1.mkv","size":500,"quality":{"quality":{"name":"WEBDL-1080p"}}}},{"id":8,"seasonNumber":2,"episodeNumber":2,"title":"Next"}]`,
		"PUT /api/v3/episode/monitor": `[]`,
		"POST /api/v3/command":        `{}`,
		"GET /api/v3/movie/4":         `{"path":"/films/Film","sizeOnDisk":900,"movieFile":{"relativePath":"Film.mkv","size":900,"quality":{"quality":{"name":"Bluray-1080p"}}}}`,
	})
	show := build(t, "sonarr", server.Settings())
	got, err := show.(apps.Detailer).Details(ctx, "1")
	if err != nil || got.Size != 500 || len(got.Episodes) != 2 || got.Episodes[0].File.Quality != "WEBDL-1080p" || got.Episodes[1].AirDate != nil || got.Episodes[1].File != nil {
		t.Fatalf("%+v %v", got, err)
	}
	if !strings.Contains(server.Last().Query, "seriesId=1") {
		t.Fatal(server.Last().Query)
	}
	episodes := show.(apps.Episodes)
	for body, run := range map[string]func() error{
		`{"episodeIds":[7,8],"monitored":false}`:                func() error { return episodes.SetEpisodesMonitored(ctx, []string{"7", "8"}, false) },
		`{"episodeIds":[8],"name":"EpisodeSearch"}`:             func() error { return episodes.SearchEpisodes(ctx, []string{"8"}) },
		`{"name":"SeasonSearch","seasonNumber":2,"seriesId":1}`: func() error { return episodes.SearchSeason(ctx, "1", 2) },
	} {
		if err := run(); err != nil || strings.TrimSpace(server.Last().Body) != body {
			t.Fatalf("sent %s want %s: %v", server.Last().Body, body, err)
		}
	}
	for _, ids := range [][]string{nil, {"0"}, {"../1"}} {
		if episodes.SearchEpisodes(ctx, ids) == nil {
			t.Fatal("accepted", ids)
		}
	}
	film := build(t, "radarr", server.Settings())
	got, err = film.(apps.Detailer).Details(ctx, "4")
	if err != nil || got.File == nil || got.File.Quality != "Bluray-1080p" || len(got.Episodes) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if film.(apps.Episodes).SearchEpisodes(ctx, []string{"1"}) == nil {
		t.Fatal("searched episodes of a film")
	}
}
