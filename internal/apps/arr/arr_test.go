package arr

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/apps/apptest"
)

var ctx = context.Background()

func build(t *testing.T, id string, s apps.Settings) apps.App {
	t.Helper()
	for _, k := range Kinds() {
		if k.ID == id {
			a, err := k.New(s)
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
	}
	t.Fatal("unknown kind " + id)
	return nil
}

func TestSonarr(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/v3/system/status": `{"version":"4.0"}`,
		"GET /api/v3/series":        `[{"id":1,"title":"Show","tvdbId":11,"monitored":true,"statistics":{"episodeFileCount":2,"episodeCount":5},"images":[{"coverType":"poster","remoteUrl":"https://img/p.jpg"}]}]`,
		"GET /api/v3/series/lookup": `[{"title":"New","tvdbId":22,"seasons":[{"seasonNumber":1}]}]`,
		"POST /api/v3/series":       `{}`,
		"POST /api/v3/command":      `{}`,
		"PUT /api/v3/series/editor": `[]`,
		"GET /api/v3/queue":         `{"records":[{"id":3,"title":"Ep","size":100,"sizeleft":25,"status":"downloading"}]}`,
		"GET /api/v3/calendar":      `[{"title":"Pilot","seasonNumber":1,"episodeNumber":2,"airDateUtc":"2026-01-02T20:00:00Z","series":{"title":"Show"}}]`,
	})
	a := build(t, "sonarr", server.Settings())
	if info, err := a.Test(ctx); err != nil || info.Version != "4.0" || server.Last().Header.Get("X-Api-Key") != "key" {
		t.Fatal(info, err)
	}
	items, err := a.(apps.Library).Library(ctx)
	if err != nil || items[0].Have != 2 || items[0].Total != 5 || items[0].Poster == "" || items[0].ExternalID != "11" {
		t.Fatalf("%+v %v", items, err)
	}
	if err := a.(apps.Adder).Add(ctx, apps.AddRequest{ExternalID: "22", Profile: "1", RootFolder: "/tv", Monitored: true, Search: true}); err != nil {
		t.Fatal(err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(server.Last().Body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["rootFolderPath"] != "/tv" || sent["qualityProfileId"] != 1.0 || sent["seasons"] == nil || sent["addOptions"].(map[string]any)["searchForMissingEpisodes"] != true {
		t.Fatalf("add body: %v", sent)
	}
	if err := a.(apps.Adder).Add(ctx, apps.AddRequest{ExternalID: "99", Profile: "1", RootFolder: "/tv"}); err == nil {
		t.Fatal("added a different title")
	}
	if err := a.(apps.Monitor).SetMonitored(ctx, "1", false); err != nil {
		t.Fatal(err)
	}
	if err := a.(apps.Searcher).SearchNow(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if jobs, err := a.(apps.Queue).Jobs(ctx); err != nil || jobs[0].Progress != 0.75 {
		t.Fatal(jobs, err)
	}
	events, err := a.(apps.Calendar).Calendar(ctx, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 9, 0, 0, 0, 0, time.UTC))
	if err != nil || events[0].Title != "Show" || events[0].Subtitle != "S01E02 Pilot" {
		t.Fatal(events, err)
	}
}

func TestRadarrAndChaptarr(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/v3/movie":    `[{"id":1,"title":"Film","tmdbId":5,"hasFile":true}]`,
		"GET /api/v3/calendar": `[{"title":"Film","inCinemas":"2025-01-01T00:00:00Z","digitalRelease":"2026-01-03T00:00:00Z"}]`,
		"GET /api/v1/book":     `[{"id":2,"title":"Book","author":{"authorName":"Writer"},"statistics":{"bookFileCount":1},"releaseDate":"2020-05-05T00:00:00Z"}]`,
	})
	films := build(t, "radarr", server.Settings())
	items, err := films.(apps.Library).Library(ctx)
	if err != nil || items[0].Have != 1 || items[0].ExternalID != "5" {
		t.Fatal(items, err)
	}
	events, err := films.(apps.Calendar).Calendar(ctx, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 9, 0, 0, 0, 0, time.UTC))
	if err != nil || events[0].Date.Day() != 3 {
		t.Fatal(events, err)
	}
	books := build(t, "chaptarr", server.Settings())
	items, err = books.(apps.Library).Library(ctx)
	if err != nil || items[0].Subtitle != "Writer" || items[0].Year != 2020 || items[0].Have != 1 {
		t.Fatal(items, err)
	}
}
