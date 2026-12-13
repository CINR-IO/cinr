package main

import (
	"context"
	"encoding/json"
	"github.com/CINR-IO/cinr/internal/connections"
	"github.com/CINR-IO/cinr/internal/secrets"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func migrationFixture(root string) map[string]json.RawMessage {
	return map[string]json.RawMessage{"rootfolder": json.RawMessage(`[{"path":"/old/movies"}]`), "qualityprofile": json.RawMessage(`[{"id":4,"name":"HD","upgradeAllowed":true,"cutoff":3,"items":[{"id":3,"allowed":true,"quality":{"id":3,"name":"WEB-DL 1080p"}}]}]`), "movie": json.RawMessage(`[{"id":1,"tmdbId":42,"title":"Example Movie","year":2025,"path":"/old/movies/Example Movie","qualityProfileId":4,"monitored":true,"tags":[2]}]`), "tag": json.RawMessage(`[{"id":2,"label":"test"}]`), "namingconfig": json.RawMessage(`{"renameMovies":true}`), "qualitydefinition": json.RawMessage(`[]`), "customformat": json.RawMessage(`[]`)}
}
func TestMigrationTransactionAndPreservedSettings(t *testing.T) {
	db := acquisitionDB(t)
	root := t.TempDir()
	data := migrationFixture(root)
	s, e := normalizeMigration(db, "radarr", data, map[string]string{"/old/movies": root}, root)
	if e != nil || len(s.Issues) > 0 {
		t.Fatal(s, e)
	}
	if len(s.Titles) != 1 || s.Titles[0].Path != root {
		t.Fatal(s)
	}
	if e = importMigration(db, s); e != nil {
		t.Fatal(e)
	}
	var n int
	db.QueryRow("SELECT count(*) FROM titles").Scan(&n)
	if n != 1 {
		t.Fatal(n)
	}
	var raw string
	if e = db.QueryRow("SELECT value FROM settings WHERE key='migration:radarr:settings'").Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var preserved map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &preserved) != nil || string(preserved["namingconfig"]) != string(data["namingconfig"]) {
		t.Fatal(raw)
	}
	// The second title is invalid; profile and first title writes must roll back together.
	s.Profiles[0].Name = "Other"
	s.Profiles[0].ID = 5
	s.Titles[0].TMDB = 43
	s.Titles[0].Profile = 5
	s.Titles = append(s.Titles, migrationTitle{TMDB: 44, Name: "Invalid", Profile: 999})
	if e = importMigration(db, s); e == nil {
		t.Fatal("invalid transaction accepted")
	}
	db.QueryRow("SELECT count(*) FROM titles").Scan(&n)
	if n != 1 {
		t.Fatal("partial migration committed")
	}
}
func TestMigrationMappingRequiresReview(t *testing.T) {
	db := acquisitionDB(t)
	root := t.TempDir()
	s, e := normalizeMigration(db, "radarr", migrationFixture(root), map[string]string{"/old/movies": filepath.Join(root, "missing")}, root)
	if e != nil {
		t.Fatal(e)
	}
	if len(s.Issues) == 0 {
		t.Fatal("invalid mapping accepted")
	}
	if e = importMigration(db, s); e == nil {
		t.Fatal("unresolved preview imported")
	}
}
func TestMigrationActivatesTagsDefinitionsAndSupportedFormats(t *testing.T) {
	db := acquisitionDB(t)
	root := t.TempDir()
	data := migrationFixture(root)
	data["qualityprofile"] = json.RawMessage(`[{"id":4,"name":"HD","upgradeAllowed":true,"cutoff":3,"formatItems":[{"format":7,"score":50}],"items":[{"id":3,"allowed":true,"quality":{"id":3,"name":"WEBDL-1080p"}}]}]`)
	data["customformat"] = json.RawMessage(`[{"id":7,"name":"HEVC","specifications":[{"implementation":"ReleaseTitleSpecification","negate":false,"fields":[{"name":"value","value":"(?i)x265"}]}]}]`)
	data["qualitydefinition"] = json.RawMessage(`[{"quality":{"name":"WEBDL-1080p"},"minSize":1,"maxSize":100}]`)
	data["namingconfig"] = json.RawMessage(`{"standardMovieFormat":"{Movie Title} ({Release Year}) {Quality Full}","movieFolderFormat":"{Movie Title} ({Release Year})"}`)
	s, e := normalizeMigration(db, "radarr", data, map[string]string{"/old/movies": root}, root)
	if e != nil {
		t.Fatal(e)
	}
	if len(s.Profiles[0].Review) > 0 || s.Profiles[0].Profile.Qualities[0] != "WEB-DL 1080p" || len(s.Profiles[0].Profile.Formats) != 1 {
		t.Fatal(s.Profiles)
	}
	if e = importMigration(db, s); e != nil {
		t.Fatal(e)
	}
	var tag string
	if e = db.QueryRow("SELECT label FROM media_tags").Scan(&tag); e != nil || tag != "test" {
		t.Fatal(tag, e)
	}
	var raw string
	if e = db.QueryRow("SELECT value FROM settings WHERE key='quality_definitions:movie'").Scan(&raw); e != nil {
		t.Fatal(e)
	}
	if loadNaming(db).MovieFolder != "{Title} ({Year})" {
		t.Fatal("naming was not activated")
	}
}
func TestSourceEpisodeMonitoringAndReadOnlyFileAssociation(t *testing.T) {
	db := acquisitionDB(t)
	root := t.TempDir()
	folder := filepath.Join(root, "Example Show")
	os.MkdirAll(folder, 0755)
	file := filepath.Join(folder, "Example.Show.S01E01.1080p.WEB-DL.mkv")
	os.WriteFile(file, []byte("existing media unchanged"), 0600)
	data := migrationFixture(root)
	data["rootfolder"] = json.RawMessage(`[{"path":"/old/tv"}]`)
	data["series"] = json.RawMessage(`[{"id":9,"tmdbId":42,"title":"Example Show","year":2025,"path":"/old/tv/Example Show","qualityProfileId":4,"monitored":true,"seasons":[{"seasonNumber":1,"monitored":false}]}]`)
	data["episode"] = json.RawMessage(`[{"seriesId":9,"seasonNumber":1,"episodeNumber":1,"title":"Pilot","airDate":"2025-01-01","monitored":false,"episodeFileId":7}]`)
	data["episodefile"] = json.RawMessage(`[{"id":7,"path":"/old/tv/Example Show/Example.Show.S01E01.1080p.WEB-DL.mkv","quality":{"quality":{"name":"WEBDL-1080p"}}}]`)
	s, e := normalizeMigration(db, "sonarr", data, map[string]string{"/old/tv": root}, root)
	if e != nil {
		t.Fatal(e)
	}
	if e = importMigration(db, s); e != nil {
		t.Fatal(e)
	}
	var monitored bool
	if e = db.QueryRow("SELECT monitored FROM episodes").Scan(&monitored); e != nil || monitored {
		t.Fatal("source monitoring lost", e)
	}
	var path string
	if e = db.QueryRow("SELECT path FROM media_files").Scan(&path); e != nil || path != file {
		t.Fatal(path, e)
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "existing media unchanged" {
		t.Fatal("source media changed", e)
	}
}
func TestDiscoveryUsesOnlyReadOnlySourceAPIs(t *testing.T) {
	root := t.TempDir()
	data := migrationFixture(root)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.Header.Get("X-Api-Key") != "fixture-key" {
			t.Error("unexpected source mutation or missing key")
		}
		name := strings.TrimPrefix(r.URL.Path, "/api/v3/")
		raw, ok := data[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
	}))
	defer server.Close()
	t.Setenv("RADARR_URL", server.URL)
	t.Setenv("RADARR_API_KEY", "fixture-key")
	got, e := discoverArr(context.Background(), "radarr")
	if e != nil || len(got) != 7 || calls != 7 {
		t.Fatal(got, e, calls)
	}
	// With nothing in the environment the saved connection is used.
	t.Setenv("RADARR_URL", "")
	t.Setenv("RADARR_API_KEY", "")
	db, e := openDatabase(filepath.Join(t.TempDir(), "cinr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	box, e := secrets.New(strings.Repeat("k", 32))
	if e != nil {
		t.Fatal(e)
	}
	conns, e := connections.Open(db, box, catalog())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = discoverArr(context.Background(), "radarr", conns); e == nil {
		t.Fatal("read an app that was never connected")
	}
	if _, e = conns.Save(connections.Connection{App: "radarr", Name: "Radarr", URL: server.URL, APIKey: "fixture-key"}); e != nil {
		t.Fatal(e)
	}
	if got, e = discoverArr(context.Background(), "radarr", conns); e != nil || len(got) != 7 || calls != 14 {
		t.Fatal(got, e, calls)
	}
}
