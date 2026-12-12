package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CINR-IO/cinr/internal/indexer"
	"github.com/CINR-IO/cinr/internal/quality"
)

type managed struct {
	t                *testing.T
	a                *acquisition
	mux              *http.ServeMux
	media, downloads string
}

// manageFixture holds one series with a three episode season and one film.
func manageFixture(t *testing.T) *managed {
	t.Helper()
	db := acquisitionDB(t)
	for _, schema := range []error{catalogueSchema(db), tagsSchema(db)} {
		if schema != nil {
			t.Fatal(schema)
		}
	}
	f := &managed{t: t, media: t.TempDir(), downloads: t.TempDir(), mux: http.NewServeMux()}
	f.a = &acquisition{db: db, root: f.media, downloadRoot: f.downloads, audit: func(string) {},
		enabled: func(string) bool { return true }, builtin: func(string) bool { return true }}
	profile := encode(quality.Profile{Qualities: []string{"WEB-DL 720p", "WEB-DL 1080p"}, Upgrade: true, Cutoff: "WEB-DL 1080p", MaxMB: 100})
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO quality_profiles VALUES(1,'tv','HD',?)", []any{profile}},
		{"INSERT INTO quality_profiles VALUES(2,'movie','HD',?)", []any{profile}},
		{"INSERT INTO titles VALUES(1,'tv',7,'Example Show','','','2025',?,1,1)", []any{f.media}},
		{"INSERT INTO titles VALUES(2,'movie',8,'Example Film','','','2025',?,2,1)", []any{f.media}},
		{"INSERT INTO episodes VALUES(1,1,1,'One','','2025-01-01',1),(1,1,2,'Two','','2025-01-08',1),(1,1,3,'Three','','2025-01-15',1)", nil},
	} {
		if _, e := db.Exec(q.sql, q.args...); e != nil {
			t.Fatal(e)
		}
	}
	registerManage(f.mux, f.a)
	return f
}

func (f *managed) write(root, name string) string {
	f.t.Helper()
	path := filepath.Join(root, name)
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		f.t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(name), 0600); e != nil {
		f.t.Fatal(e)
	}
	return path
}

func (f *managed) call(method, path, body string, want int) string {
	f.t.Helper()
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	if w.Code != want {
		f.t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func (f *managed) post(path string, v any, want int) string {
	f.t.Helper()
	return f.call("POST", path, encode(v), want)
}

func (f *managed) wanted() []wantedItem {
	f.t.Helper()
	var out []wantedItem
	if e := json.Unmarshal([]byte(f.call("GET", "/api/wanted", "", 200)), &out); e != nil {
		f.t.Fatal(e)
	}
	return out
}

func TestFilesMatchRenameAndDelete(t *testing.T) {
	f := manageFixture(t)
	episode := f.write(f.media, "loose/example.show.s01e01.720p.web-dl.mkv")
	subtitle := f.write(f.media, "loose/example.show.s01e01.720p.web-dl.en.srt")
	outside := f.write(f.downloads, "Elsewhere.2025.mkv")

	if body := f.call("GET", "/api/files?status=unmatched&q=example", "", 200); !strings.Contains(body, `"total":1`) || !strings.Contains(body, `"season":1`) {
		t.Fatal(body)
	}
	// Only files inside a library can be matched or deleted.
	f.post("/api/files/match", map[string]any{"path": outside, "title_id": 2}, 400)
	f.post("/api/files/delete", map[string]any{"path": outside}, 400)
	f.post("/api/files/delete", map[string]any{"path": f.media + "/loose/../../x.mkv"}, 400)
	f.post("/api/files/delete", map[string]any{"path": subtitle}, 400)
	f.post("/api/files/match", map[string]any{"path": episode, "title_id": 1, "season": 1, "episode": 9}, 400)

	f.post("/api/files/match", map[string]any{"path": episode, "title_id": 1, "season": 1, "episode": 1}, 204)
	second := f.write(f.media, "loose/other.mkv")
	f.post("/api/files/match", map[string]any{"path": second, "title_id": 1, "season": 1, "episode": 1}, 409)
	if body := f.call("GET", "/api/media/1", "", 200); !strings.Contains(body, `"quality":"WEB-DL 720p"`) || !strings.Contains(body, `"profile_name":"HD"`) {
		t.Fatal(body)
	}
	// The 720p file is below the cutoff; the other two are missing.
	reasons := map[string]int{}
	for _, item := range f.wanted() {
		if item.TitleID == 1 {
			reasons[item.Reason]++
		}
	}
	if reasons["upgrade"] != 1 || reasons["missing"] != 2 {
		t.Fatal(reasons)
	}

	if body := f.call("GET", "/api/media/1/rename", "", 200); !strings.Contains(body, "Season 01") || !strings.Contains(body, ".en.srt") {
		t.Fatal(body)
	}
	f.call("POST", "/api/media/1/rename", "", 200)
	named := filepath.Join(f.media, "Example Show [tmdb-7]", "Season 01", "Example Show - S01E01 - WEB-DL 720p.mkv")
	if _, e := os.Stat(named); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(strings.TrimSuffix(named, ".mkv") + ".en.srt"); e != nil {
		t.Fatal(e)
	}
	if body := f.call("GET", "/api/media/1/rename", "", 200); strings.TrimSpace(body) != "[]" {
		t.Fatal(body)
	}

	f.post("/api/files/unmatch", map[string]any{"path": named}, 204)
	if _, e := os.Stat(named); e != nil {
		t.Fatal("unmatching removed the file", e)
	}
	f.post("/api/files/match", map[string]any{"path": named, "title_id": 1, "season": 1, "episode": 1}, 204)
	f.post("/api/files/delete", map[string]any{"path": named}, 204)
	if _, e := os.Stat(named); !os.IsNotExist(e) {
		t.Fatal("file kept")
	}
	if len(f.wanted()) != 4 {
		t.Fatal(f.wanted())
	}
}

func TestDeletingTitleKeepsFilesUnlessAsked(t *testing.T) {
	f := manageFixture(t)
	film := f.write(f.media, "Example.Film.2025.1080p.WEB-DL.mkv")
	f.post("/api/files/match", map[string]any{"path": film, "title_id": 2}, 204)
	f.a.db.Exec("INSERT INTO download_queue(title_id,client,release_key,data,dispatch_name,state,created,scope_key) VALUES(2,1,'k','{}','d','downloading',0,'2')")
	f.call("DELETE", "/api/media/2?files=true", "", 409)
	f.a.db.Exec("UPDATE download_queue SET state='failed'")
	f.call("DELETE", "/api/media/2", "", 204)
	if _, e := os.Stat(film); e != nil {
		t.Fatal("file removed without asking", e)
	}
	var left int
	f.a.db.QueryRow("SELECT (SELECT count(*) FROM media_files)+(SELECT count(*) FROM download_queue)").Scan(&left)
	if left != 0 {
		t.Fatal("records kept", left)
	}
	episode := f.write(f.media, "Example.Show.S01E02.1080p.WEB-DL.mkv")
	f.post("/api/files/match", map[string]any{"path": episode, "title_id": 1, "season": 1, "episode": 2}, 204)
	f.call("DELETE", "/api/media/1?files=true", "", 204)
	if _, e := os.Stat(episode); !os.IsNotExist(e) {
		t.Fatal("file kept")
	}
	if _, e := os.Stat(f.media); e != nil {
		t.Fatal("library folder removed")
	}
	f.call("GET", "/api/media/1", "", 404)
}

// TestSeasonSearchGrabsAPackAndImportsIt follows a season from indexer to disk.
func TestSeasonSearchGrabsAPackAndImportsIt(t *testing.T) {
	f := manageFixture(t)
	existing := f.write(f.media, "Example.Show.S01E01.1080p.WEB-DL.mkv")
	f.post("/api/files/match", map[string]any{"path": existing, "title_id": 1, "season": 1, "episode": 1}, 204)
	pack := filepath.Join(f.downloads, "Example.Show.S01.1080p.WEB-DL")
	for _, name := range []string{"Example.Show.S01E01.1080p.WEB-DL.mkv", "Example.Show.S01E02.1080p.WEB-DL.mkv", "Example.Show.S01E03.1080p.WEB-DL.mkv", "example.show.s01e02.sample.mkv"} {
		f.write(pack, name)
	}
	queries := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch {
		case r.URL.Path == "/indexer":
			queries = append(queries, r.URL.Query().Get("t")+" "+r.URL.Query().Get("season")+" "+r.URL.Query().Get("ep"))
			w.Header().Set("Content-Type", "application/xml")
			items := ""
			for i, name := range []string{"Example.Show.S01E02.720p.WEB-DL", "Example.Show.S01.1080p.WEB-DL", "Example.Show.S02.1080p.WEB-DL"} {
				items += fmt.Sprintf(`<item><title>%s</title><guid>%d</guid><enclosure url="https://fixture.invalid/%d.nzb" length="3000000"/></item>`, name, i, i)
			}
			io.WriteString(w, "<rss><channel>"+items+"</channel></rss>")
		case r.Form.Get("mode") == "addurl":
			w.Write([]byte(`{"status":true,"nzo_ids":["pack"]}`))
		case r.Form.Get("mode") == "queue":
			w.Write([]byte(`{"queue":{"slots":[]}}`))
		case r.Form.Get("mode") == "history":
			jsonResponse(w, map[string]any{"history": map[string]any{"slots": []map[string]any{{"nzo_id": "pack", "name": "pack", "status": "Completed", "storage": pack, "category": "cinr"}}}})
		}
	}))
	defer server.Close()
	f.a.conns = sabStore(t, f.a.db, server.URL)
	f.a.box = testBox(t)
	if e := saveIndexer(f.a.db, f.a.box, indexer.Config{Name: "Fixture", URL: server.URL + "/indexer", Enabled: true, Protocol: "usenet"}); e != nil {
		t.Fatal(e)
	}

	found, e := f.a.searchFor(context.Background(), 1, target{Season: 1})
	if e != nil || len(found) != 3 || queries[0] != "tvsearch 1 " {
		t.Fatal(found, e, queries)
	}
	if !found[0].Decision.Accepted || found[0].Release.Title != "Example.Show.S01.1080p.WEB-DL" {
		t.Fatalf("pack should lead: %+v", found[0])
	}
	if found[2].Decision.Accepted {
		t.Fatal("accepted another season")
	}
	if body := f.call("POST", "/api/media/1/grab?season=1", "", 200); !strings.Contains(body, "Example.Show.S01.1080p.WEB-DL") || strings.Contains(body, "E02.720p") {
		t.Fatal(body)
	}
	// While the pack downloads, its episodes are spoken for.
	one, e := f.a.searchFor(context.Background(), 1, target{Season: 1, Episode: 2})
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range one {
		if c.Decision.Accepted {
			t.Fatal("accepted alongside the pack", c)
		}
	}
	if e := f.a.poll(context.Background()); e != nil {
		t.Fatal(e)
	}
	qs, _ := f.a.queue()
	if len(qs) != 1 || qs[0].State != "imported" || qs[0].Title != "Example Show" {
		t.Fatalf("%+v", qs)
	}
	var files int
	f.a.db.QueryRow("SELECT count(*) FROM media_files WHERE title_id=1").Scan(&files)
	if files != 3 {
		t.Fatal(files)
	}
	var kept string
	f.a.db.QueryRow("SELECT path FROM media_files WHERE title_id=1 AND episode=1").Scan(&kept)
	if kept != existing {
		t.Fatal("replaced a file that already met the cutoff", kept)
	}
	id := fmt.Sprint(qs[0].ID)
	f.call("POST", "/api/downloads/"+id+"/retry", "", 409)
	f.call("DELETE", "/api/downloads/"+id, "", 204)
}

func TestFolderPickerStaysInTheMediaFolder(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	mux := http.NewServeMux()
	registerFolders(mux, root, func(string) {})
	f := &managed{t: t, mux: mux}
	f.post("/api/folders", map[string]any{"name": "TV"}, 200)
	if body := f.call("GET", "/api/folders", "", 200); !strings.Contains(body, `"folders":["TV"]`) {
		t.Fatal(body)
	}
	if e := os.Symlink(outside, filepath.Join(root, "link")); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{outside, root + "/..", filepath.Join(root, "link"), "/etc"} {
		f.call("GET", "/api/folders?path="+path, "", 400)
		f.post("/api/folders", map[string]any{"path": path, "name": "x"}, 400)
	}
	for _, name := range []string{"..", "a/b", ".hidden", ""} {
		f.post("/api/folders", map[string]any{"name": name}, 400)
	}
}
