package main

import (
	"context"
	"database/sql"
	dl "github.com/CINR-IO/cinr/internal/download"
	"github.com/CINR-IO/cinr/internal/indexer"
	"github.com/CINR-IO/cinr/internal/quality"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func acquisitionDB(t *testing.T) *sql.DB {
	t.Helper()
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "cinr.db"))
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	db.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT)")
	registerMedia(http.NewServeMux(), db, t.TempDir())
	if e = acquisitionSchema(db); e != nil {
		t.Fatal(e)
	}
	return db
}
func TestAcquisitionImportAndRestart(t *testing.T) {
	db := acquisitionDB(t)
	media, downloads := t.TempDir(), t.TempDir()
	file := filepath.Join(downloads, "Example.Movie.2025.1080p.WEB-DL.mkv")
	os.WriteFile(file, []byte("isolated media"), 0600)
	profile := quality.Profile{Qualities: []string{"WEB-DL 1080p"}, MaxMB: 20000}
	db.Exec("INSERT INTO quality_profiles(id,kind,name,data) VALUES(1,'movie','HD',?)", encode(profile))
	db.Exec("INSERT INTO titles VALUES(1,'movie',42,'Example Movie','','','2025',?,1,1)", media)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.Form.Get("mode") {
		case "addurl":
			w.Write([]byte(`{"status":true,"nzo_ids":["test1"]}`))
		case "queue":
			w.Write([]byte(`{"queue":{"slots":[]}}`))
		case "history":
			jsonResponse(w, map[string]any{"history": map[string]any{"slots": []map[string]any{{"nzo_id": "test1", "name": "test", "status": "Completed", "storage": file, "category": "cinr"}}}})
		}
	}))
	defer server.Close()
	saveConfig(db, "download_clients", 0, dl.Config{Kind: "sabnzbd", URL: server.URL, Category: "cinr"})
	release := indexer.Release{Title: "Example.Movie.2025.1080p.WEB-DL", GUID: "one", URL: "https://indexer.test/one", Size: 100, Protocol: "usenet"}
	db.Exec("INSERT INTO release_candidates VALUES('candidate',1,?,unixepoch())", encode(release))
	a := &acquisition{db: db, root: media, downloadRoot: downloads, audit: func(string) {}}
	if _, e := a.submit(context.Background(), "candidate", 1); e != nil {
		t.Fatal(e)
	}
	// Recreate the service to prove queue state, client settings and candidates are in SQLite.
	a = &acquisition{db: db, root: media, downloadRoot: downloads, audit: func(string) {}}
	if e := a.poll(context.Background()); e != nil {
		t.Fatal(e)
	}
	qs, e := a.queue()
	if e != nil || len(qs) != 1 || qs[0].State != "imported" {
		t.Fatalf("%+v %v", qs, e)
	}
	if _, e = a.submit(context.Background(), "candidate", 1); e == nil {
		t.Fatal("duplicate accepted")
	}
	var path string
	if e = db.QueryRow("SELECT path FROM media_files").Scan(&path); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "isolated media" {
		t.Fatal(e)
	}
	if _, e = os.Stat(file); e != nil {
		t.Fatal("source was deleted")
	}
	if e = a.poll(context.Background()); e != nil {
		t.Fatal(e)
	}
}
func TestRemoteMappingBoundary(t *testing.T) {
	root := t.TempDir()
	c := dl.Config{RemotePath: "/remote/downloads", LocalPath: root}
	if _, e := mapDownload(c, "/remote/downloads-evil/file", root); e == nil {
		t.Fatal("prefix confusion accepted")
	}
	if p, e := mapDownload(c, "/remote/downloads/Example/a.mkv", root); e != nil || p != filepath.Join(root, "Example/a.mkv") {
		t.Fatal(p, e)
	}
}
func TestFailedDownloadCreatesBlocklist(t *testing.T) {
	db := acquisitionDB(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("mode") == "queue" {
			w.Write([]byte(`{"queue":{"slots":[]}}`))
			return
		}
		w.Write([]byte(`{"history":{"slots":[{"nzo_id":"failed1","name":"failed","status":"Failed","category":"cinr","fail_message":"repair failed"}]}}`))
	}))
	defer s.Close()
	saveConfig(db, "download_clients", 0, dl.Config{Kind: "sabnzbd", URL: s.URL, Category: "cinr"})
	db.Exec("INSERT INTO download_queue(title_id,client,release_key,data,remote_id,dispatch_name,state,created,scope_key) VALUES(1,1,'bad-release','{\"title\":\"Bad Movie\"}','failed1','dispatch','downloading',0,'1')")
	a := &acquisition{db: db, root: t.TempDir(), downloadRoot: t.TempDir(), audit: func(string) {}}
	if e := a.poll(context.Background()); e != nil {
		t.Fatal(e)
	}
	var state, reason string
	if e := db.QueryRow("SELECT state,error FROM download_queue").Scan(&state, &reason); e != nil || state != "failed" || reason != "repair failed" {
		t.Fatal(state, reason, e)
	}
	if e := db.QueryRow("SELECT reason FROM release_blocklist WHERE release_key='bad-release'").Scan(&reason); e != nil {
		t.Fatal(e)
	}
}

func TestUnknownExistingQualityRequiresReview(t *testing.T) {
	db := acquisitionDB(t)
	media, downloads := t.TempDir(), t.TempDir()
	old := filepath.Join(media, "Existing.mkv")
	source := filepath.Join(downloads, "Example.Movie.2025.1080p.WEB-DL.mkv")
	os.WriteFile(old, []byte("existing media"), 0600)
	os.WriteFile(source, []byte("new media"), 0600)
	db.Exec("INSERT INTO media_files(title_id,season,episode,path,quality,size) VALUES(1,0,0,?,'',14)", old)
	a := &acquisition{db: db, root: media, downloadRoot: downloads, audit: func(string) {}}
	title := Title{ID: 1, Kind: "movie", Name: "Example Movie", Year: "2025", Path: media}
	profile := quality.Profile{Qualities: []string{"WEB-DL 1080p"}, Upgrade: true, Cutoff: "WEB-DL 1080p"}
	release := indexer.Release{Title: "Example.Movie.2025.1080p.WEB-DL", Size: 100}
	if a.decision(title, profile, release).Accepted {
		t.Fatal("unknown existing quality bypassed duplicate protection")
	}
	if e := a.publishMedia(context.Background(), title, profile, source, 0, 0, release.Title, release.Size); e == nil {
		t.Fatal("unknown existing quality was automatically upgraded")
	}
	if b, e := os.ReadFile(old); e != nil || string(b) != "existing media" {
		t.Fatal("existing media changed", e)
	}
}
