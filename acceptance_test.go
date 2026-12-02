package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	dl "github.com/CINR-IO/cinr/internal/download"
	"github.com/CINR-IO/cinr/internal/indexer"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type rewriteTMDBTransport struct{ base *url.URL }

func (rt rewriteTMDBTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api.themoviedb.org" {
		return http.DefaultTransport.RoundTrip(r)
	}
	clone := r.Clone(r.Context())
	u := *r.URL
	u.Host = rt.base.Host
	u.Scheme = rt.base.Scheme
	clone.URL = &u
	return http.DefaultTransport.RoundTrip(clone)
}

// TestAlphaFixtureAcceptance crosses module boundaries using only isolated files and mocks.
func TestAlphaFixtureAcceptance(t *testing.T) {
	db := acquisitionDB(t)
	if e := catalogueSchema(db); e != nil {
		t.Fatal(e)
	}
	media, downloads := t.TempDir(), t.TempDir()
	source := filepath.Join(downloads, "Example.Movie.2025.1080p.WEB-DL.mkv")
	content := []byte("isolated acceptance media")
	if e := os.WriteFile(source, content, 0600); e != nil {
		t.Fatal(e)
	}
	var mu sync.Mutex
	refreshed := false
	members := map[string]bool{}
	created := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/3/movie/42":
			jsonResponse(w, map[string]any{"id": 42, "title": "Example Movie", "overview": "Fixture metadata", "poster_path": "/fixture.jpg", "release_date": "2025-01-01", "runtime": 90, "credits": map[string]any{"cast": []map[string]string{{"name": "Fixture Actor"}}}})
		case "/3/movie/42/watch/providers":
			jsonResponse(w, map[string]any{"results": map[string]any{"GB": map[string]any{"flatrate": []map[string]int{{"provider_id": 8}}}}})
		case "/indexer":
			w.Header().Set("Content-Type", "application/xml")
			if r.URL.Query().Get("t") == "caps" {
				io.WriteString(w, "<caps/>")
				return
			}
			io.WriteString(w, `<rss><channel><item><title>Example.Movie.2025.1080p.WEB-DL</title><guid>fixture-release</guid><enclosure url="https://fixture.invalid/download.nzb" length="1024"/></item></channel></rss>`)
		case "/sab/api":
			r.ParseForm()
			switch r.Form.Get("mode") {
			case "version":
				jsonResponse(w, map[string]string{"version": "fixture"})
			case "addurl":
				jsonResponse(w, map[string]any{"status": true, "nzo_ids": []string{"fixture-job"}})
			case "queue":
				jsonResponse(w, map[string]any{"queue": map[string]any{"slots": []any{}}})
			case "history":
				jsonResponse(w, map[string]any{"history": map[string]any{"slots": []map[string]string{{"nzo_id": "fixture-job", "name": "fixture", "category": "cinr", "status": "Completed", "storage": source}}}})
			default:
				http.Error(w, "unsupported fixture mode", 400)
			}
		case "/Library/Refresh":
			if r.Method != "POST" {
				t.Error("wrong refresh method")
			}
			refreshed = true
			w.WriteHeader(204)
		case "/Items":
			items := []embyItem{}
			if r.URL.Query().Get("ParentId") != "" {
				if members["emby42"] {
					items = append(items, embyItem{ID: "emby42", Name: "Example Movie", Type: "Movie"})
				}
			} else if refreshed {
				items = append(items, embyItem{ID: "emby42", Name: "Example Movie", Type: "Movie", ProviderIDs: map[string]string{"Tmdb": "42"}})
			}
			jsonResponse(w, embyPage{Items: items, TotalRecordCount: len(items)})
		case "/Collections":
			if r.Method != "POST" {
				t.Error("wrong collection create method")
			}
			created = true
			members[r.URL.Query().Get("Ids")] = true
			jsonResponse(w, map[string]string{"Id": "cinr-collection"})
		case "/Items/cinr-collection":
			if !created {
				http.NotFound(w, r)
				return
			}
			jsonResponse(w, embyItem{ID: "cinr-collection", Name: "CINR · Fixture Service", Type: "BoxSet"})
		case "/Collections/cinr-collection/Items":
			for _, id := range strings.Split(r.URL.Query().Get("Ids"), ",") {
				if r.Method == "POST" {
					members[id] = true
				} else if r.Method == "DELETE" {
					delete(members, id)
				} else {
					t.Error("unexpected collection operation")
				}
			}
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	previous := collectionClient
	collectionClient = &http.Client{Timeout: 5 * time.Second, Transport: rewriteTMDBTransport{base: base}}
	t.Cleanup(func() { collectionClient = previous })
	t.Setenv("TMDB_API_KEY", "fixture")
	t.Setenv("EMBY_URL", server.URL)
	t.Setenv("EMBY_API_KEY", "fixture")
	snapshot, e := normalizeMigration(db, "radarr", migrationFixture(media), map[string]string{"/old/movies": media}, media)
	if e != nil {
		t.Fatal(e)
	}
	if e = importMigration(db, snapshot); e != nil {
		t.Fatal(e)
	}
	var titleID int64
	if e = db.QueryRow("SELECT id FROM titles WHERE tmdb=42").Scan(&titleID); e != nil {
		t.Fatal(e)
	}
	if e = refreshTitle(context.Background(), db, titleID); e != nil {
		t.Fatal(e)
	}
	var poster, overview string
	if e = db.QueryRow("SELECT poster,overview FROM titles WHERE id=?", titleID).Scan(&poster, &overview); e != nil || poster != "/fixture.jpg" || overview != "Fixture metadata" {
		t.Fatal(poster, overview, e)
	}
	if e = saveConfig(db, "indexers", 0, indexer.Config{Name: "Fixture", URL: server.URL + "/indexer", Protocol: "usenet", Categories: []int{2000}, Enabled: true}); e != nil {
		t.Fatal(e)
	}
	if e = saveConfig(db, "download_clients", 0, dl.Config{Name: "Fixture SAB", Kind: "sabnzbd", URL: server.URL + "/sab", Category: "cinr"}); e != nil {
		t.Fatal(e)
	}
	a := &acquisition{db: db, root: media, downloadRoot: downloads, audit: func(string) {}}
	candidates, e := a.search(context.Background(), titleID)
	if e != nil || len(candidates) != 1 || !candidates[0].Decision.Accepted {
		t.Fatal(candidates, e)
	}
	if _, e = a.submit(context.Background(), candidates[0].ID, 1); e != nil {
		t.Fatal(e)
	}
	if e = a.poll(context.Background()); e != nil {
		t.Fatal(e)
	}
	var imported string
	if e = db.QueryRow("SELECT path FROM media_files WHERE title_id=?", titleID).Scan(&imported); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(imported); e != nil || !bytes.Equal(b, content) {
		t.Fatal("import content differs", e)
	}
	if b, e := os.ReadFile(source); e != nil || !bytes.Equal(b, content) {
		t.Fatal("download source changed", e)
	}
	mu.Lock()
	wasRefreshed := refreshed
	mu.Unlock()
	if !wasRefreshed {
		t.Fatal("Emby refresh was not triggered")
	}
	if _, e = db.Exec("CREATE TABLE collections(id INTEGER PRIMARY KEY,name TEXT,region TEXT,provider INTEGER,members TEXT,updated INTEGER,emby_id TEXT)"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO collections VALUES(1,'Fixture Service','GB',8,'[]',0,'')"); e != nil {
		t.Fatal(e)
	}
	items, e := catalogueCollectionItems(db)
	if e != nil {
		t.Fatal(e)
	}
	if e = refreshCollection(context.Background(), db, Collection{ID: 1, Name: "Fixture Service", Region: "GB", Provider: 8}, items); e != nil {
		t.Fatal(e)
	}
	mux := http.NewServeMux()
	var publishingMu sync.Mutex
	registerCollectionPublishing(mux, db, &publishingMu, func(string) {})
	previewRequest := httptest.NewRequest("POST", "/api/collections/1/preview", strings.NewReader("{}"))
	previewResponse := httptest.NewRecorder()
	mux.ServeHTTP(previewResponse, previewRequest)
	if previewResponse.Code != 200 {
		t.Fatal(previewResponse.Code, previewResponse.Body.String())
	}
	var plan collectionPlan
	if e = json.Unmarshal(previewResponse.Body.Bytes(), &plan); e != nil || len(plan.Add) != 1 {
		t.Fatal(plan, e)
	}
	publishResponse := httptest.NewRecorder()
	mux.ServeHTTP(publishResponse, httptest.NewRequest("POST", "/api/collections/1/sync", strings.NewReader(fmt.Sprintf(`{"token":%q}`, plan.Token))))
	if publishResponse.Code != 200 {
		t.Fatal(publishResponse.Code, publishResponse.Body.String())
	}
	var sequence int
	var name, dbPath string
	if e = db.QueryRow("PRAGMA database_list").Scan(&sequence, &name, &dbPath); e != nil {
		t.Fatal(e)
	}
	db.Close()
	reopened, e := sql.Open("sqlite", dbPath)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	reopened.SetMaxOpenConns(1)
	var state string
	if e = reopened.QueryRow("SELECT state FROM download_queue").Scan(&state); e != nil || state != "imported" {
		t.Fatal(state, e)
	}
	after, e := planCollection(context.Background(), reopened, 1)
	if e != nil || len(after.Add) != 0 || len(after.Remove) != 0 {
		t.Fatal(after, e)
	}
}
