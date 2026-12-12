package media

import (
	"context"
	"testing"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/apps/apptest"
)

var ctx = context.Background()

func TestJellyfinAndEmby(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /System/Info": `{"Version":"10.10"}`,
		"GET /Sessions":    `[{"UserName":"a","NowPlayingItem":{"Name":"Pilot","SeriesName":"Show"}},{"UserName":"idle"}]`,
	})
	for _, tc := range []struct {
		build        func(apps.Settings) (apps.App, error)
		header, want string
	}{{newJellyfin, "Authorization", `MediaBrowser Token="key"`}, {newEmby, "X-Emby-Token", "key"}} {
		a, err := tc.build(server.Settings())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.Test(ctx); err != nil || server.Last().Header.Get(tc.header) != tc.want {
			t.Fatal(server.Last().Header, err)
		}
		sessions, err := a.(apps.Sessions).Sessions(ctx)
		if err != nil || len(sessions) != 1 || sessions[0].Title != "Show: Pilot" {
			t.Fatal(sessions, err)
		}
	}
}

func TestSiloAndAudiobookshelf(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/v2/system/info":     `{"api_major":2,"server_version":"1.0"}`,
		"GET /status":                 `{"serverVersion":"2.1"}`,
		"GET /api/libraries":          `{"libraries":[{"id":"l1","name":"Books"}]}`,
		"GET /api/libraries/l1/items": `{"total":1,"results":[{"id":"i1","media":{"metadata":{"title":"T","authorName":"A","publishedYear":"1999"}}}]}`,
		"POST /api/libraries/l1/scan": `OK`,
	})
	s, _ := newSilo(server.Settings())
	if info, err := s.Test(ctx); err != nil || info.Version != "1.0" {
		t.Fatal(info, err)
	}
	a, _ := newAudiobookshelf(server.Settings())
	if info, err := a.Test(ctx); err != nil || info.Version != "2.1" {
		t.Fatal(info, err)
	}
	items, err := a.(apps.Library).Library(ctx)
	if err != nil || len(items) != 1 || items[0].Year != 1999 {
		t.Fatal(items, err)
	}
	if err := a.(apps.Actions).Run(ctx, "l1"); err != nil {
		t.Fatal(err)
	}
	if err := a.(apps.Actions).Run(ctx, "other"); err == nil {
		t.Fatal("ran an unknown action")
	}
}
