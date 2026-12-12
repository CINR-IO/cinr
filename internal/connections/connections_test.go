package connections

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/apps/apptest"
	"github.com/CINR-IO/cinr/internal/apps/downloads"
	"github.com/CINR-IO/cinr/internal/secrets"
)

func open(t *testing.T) (*sql.DB, *secrets.Box) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	box, err := secrets.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	return db, box
}

func store(t *testing.T, db *sql.DB, box *secrets.Box) *Store {
	t.Helper()
	s, err := Open(db, box, apps.NewCatalog(downloads.Kinds()...))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCredentialsAreSealedAndKept(t *testing.T) {
	db, box := open(t)
	s := store(t, db, box)
	id, err := s.Save(Connection{App: "sabnzbd", Name: "SAB", URL: "http://sab:8080/", APIKey: "very-secret-key"})
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := db.QueryRow("SELECT secrets FROM connections").Scan(&stored); err != nil || strings.Contains(stored, "very-secret") {
		t.Fatal("key stored in the clear", err)
	}
	// A blank key keeps the old one, but only for the same server.
	if _, err := s.Save(Connection{ID: id, App: "sabnzbd", Name: "SAB 2", URL: "http://sab:8080/sabnzbd"}); err != nil {
		t.Fatal(err)
	}
	if c, err := s.Get(id); err != nil || c.APIKey != "very-secret-key" || c.Public().APIKey != "" {
		t.Fatal(c, err)
	}
	if _, err := s.Save(Connection{ID: id, App: "sabnzbd", Name: "SAB", URL: "http://elsewhere:8080"}); err == nil {
		t.Fatal("sent the saved key to a new address")
	}
	for _, bad := range []Connection{
		{App: "nothing", Name: "x", URL: "http://a"},
		{App: "sabnzbd", URL: "http://a"},
		{App: "sabnzbd", Name: "x", URL: "file:///etc/passwd"},
		{App: "sabnzbd", Name: "x", URL: "http://a", RemotePath: "/r", LocalPath: "/etc"},
	} {
		if _, err := s.Save(bad); err == nil {
			t.Fatalf("saved %+v", bad)
		}
	}
}

func TestOldDownloadClientsMoveOver(t *testing.T) {
	db, box := open(t)
	for _, q := range []string{
		"CREATE TABLE download_clients(id INTEGER PRIMARY KEY,data TEXT NOT NULL)",
		`INSERT INTO download_clients VALUES(7,'{"name":"qB","kind":"qbittorrent","url":"http://qb","username":"u","password":"hunter2","category":"cinr","remote_path":"","local_path":""}')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s := store(t, db, box)
	c, err := s.Get(7)
	if err != nil || c.App != "qbittorrent" || c.Password != "hunter2" || c.Category != "cinr" {
		t.Fatal(c, err)
	}
	var left int
	if err := db.QueryRow("SELECT count(*) FROM download_clients").Scan(&left); err != nil || left != 0 {
		t.Fatal("plain text copy left behind", left, err)
	}
	// A second start changes nothing, and new IDs do not reuse old ones.
	s = store(t, db, box)
	if err := s.Delete(7); err != nil {
		t.Fatal(err)
	}
	id, err := s.Save(Connection{App: "sabnzbd", Name: "SAB", URL: "http://sab"})
	if err != nil || id <= 7 {
		t.Fatal(id, err)
	}
}

func TestRoutes(t *testing.T) {
	server := apptest.New(t, map[string]string{"POST /api": `{"queue":{"version":"4.0","slots":[]},"history":{"slots":[]}}`})
	db, box := open(t)
	s := store(t, db, box)
	on := true
	s.Enabled = func(string) bool { return on }
	mux := http.NewServeMux()
	s.Register(mux, func(string) {})
	do := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	body, _ := json.Marshal(Connection{App: "sabnzbd", Name: "SAB", URL: server.URL, APIKey: "very-secret-key"})
	w := do("POST", "/api/connections", string(body))
	var saved struct{ ID int64 }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &saved) != nil {
		t.Fatal(w.Code, w.Body)
	}
	base := "/api/connections/" + strconv.FormatInt(saved.ID, 10)
	if w := do("GET", "/api/connections", ""); strings.Contains(w.Body.String(), "very-secret") {
		t.Fatal("key returned to the browser")
	}
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", base + "/test", "", 200},
		{"GET", base + "/queue", "", 200},
		{"GET", base + "/library", "", 404},
		{"DELETE", base + "/queue/all", "", 400},
		{"POST", base + "/queue", `{"url":"file:///etc/passwd"}`, 400},
		{"GET", "/api/connections/999/queue", "", 404},
		{"GET", "/api/apps", "", 200},
	} {
		if got := do(tc.method, tc.path, tc.body); got.Code != tc.want {
			t.Errorf("%s %s = %d %s", tc.method, tc.path, got.Code, got.Body)
		}
	}
	if w := do("GET", "/api/dashboard", ""); !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatal(w.Body)
	}
	on = false
	if w := do("GET", base+"/queue", ""); w.Code != 409 {
		t.Fatal("used a switched-off module", w.Code)
	}
}
