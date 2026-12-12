package pairing

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/CINR-IO/cinr/internal/auth"
	"github.com/CINR-IO/cinr/internal/livetv"
	"github.com/CINR-IO/cinr/internal/secrets"
)

type fixture struct {
	t       *testing.T
	s       *Service
	db      *sql.DB
	tv, web *http.ServeMux
	clock   time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	for _, q := range []string{"CREATE TABLE accounts(name TEXT)", "INSERT INTO accounts VALUES('ann'),('bob'),('admin')"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	box, err := secrets.New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	playlists, err := livetv.New(db, box)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(db, playlists, "https://tv.example/", func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, s: s, db: db, tv: http.NewServeMux(), web: http.NewServeMux(), clock: time.Now()}
	s.now = func() time.Time { return f.clock }
	s.Public(f.tv)
	s.Private(f.web)
	return f
}

func (f *fixture) call(mux *http.ServeMux, user, token, method, path, body string) (int, map[string]any) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		r = auth.With(r, auth.User{Name: user, Role: auth.Customer})
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (f *fixture) poll(device string) (int, map[string]any) {
	f.clock = f.clock.Add(interval)
	return f.call(f.tv, "", "", "POST", "/api/tv/pair/token", `{"device_code":"`+device+`"}`)
}

func (f *fixture) start() (device, user string) {
	code, v := f.call(f.tv, "", "", "POST", "/api/tv/pair/start", `{"name":"Lounge","platform":"tizen"}`)
	if code != 200 || v["verification_uri"] != "https://tv.example/link" || v["verification_uri_complete"] != "https://tv.example/link?code="+v["user_code"].(string) {
		f.t.Fatal(code, v)
	}
	return v["device_code"].(string), v["user_code"].(string)
}

func TestPairing(t *testing.T) {
	f := setup(t)
	device, user := f.start()
	if _, v := f.poll(device); v["error"] != "authorization_pending" {
		t.Fatal(v)
	}
	if _, v := f.call(f.tv, "", "", "POST", "/api/tv/pair/token", `{"device_code":"`+device+`"}`); v["error"] != "slow_down" {
		t.Fatal(v)
	}
	typed := strings.ToLower(strings.ReplaceAll(user, "-", ""))
	if code, v := f.call(f.web, "ann", "", "GET", "/api/pair/"+typed, ""); code != 200 || v["name"] != "Lounge" {
		t.Fatal(code, v)
	}
	if code, _ := f.call(f.web, "ann", "", "POST", "/api/pair/approve", `{"user_code":"`+typed+`"}`); code != 204 {
		t.Fatal(code)
	}
	// Someone else cannot take the code over.
	if code, _ := f.call(f.web, "bob", "", "POST", "/api/pair/approve", `{"user_code":"`+user+`"}`); code != 404 {
		t.Fatal(code)
	}
	code, v := f.poll(device)
	if code != 200 {
		t.Fatal(code, v)
	}
	token := v["access_token"].(string)
	if _, v := f.poll(device); v["error"] != "expired_token" {
		t.Fatal("code used twice", v)
	}
	var stored int
	if err := f.db.QueryRow("SELECT count(*) FROM devices WHERE token=?", token).Scan(&stored); err != nil || stored != 0 {
		t.Fatal("token stored in the clear")
	}

	if code, _ := f.call(f.web, "ann", "", "POST", "/api/media-servers", `{"kind":"silo","name":"Home","url":"http://silo:8096/"}`); code != 204 {
		t.Fatal(code)
	}
	if code, v := f.call(f.tv, "", token, "GET", "/api/tv/config", ""); code != 200 || v["account"] != "ann" || len(v["media_servers"].([]any)) != 1 {
		t.Fatal(code, v)
	}
	if code, _ := f.call(f.tv, "", "cinrtv_wrong", "GET", "/api/tv/config", ""); code != 401 {
		t.Fatal(code)
	}
	if code, _ := f.call(f.web, "bob", "", "DELETE", "/api/devices/1", ""); code != 404 {
		t.Fatal("removed someone else's TV", code)
	}
	if code, _ := f.call(f.web, "ann", "", "DELETE", "/api/devices/1", ""); code != 204 {
		t.Fatal(code)
	}
	if code, _ := f.call(f.tv, "", token, "GET", "/api/tv/config", ""); code != 401 {
		t.Fatal("removed TV still works", code)
	}
}

func TestDeniedExpiredAndGuessed(t *testing.T) {
	f := setup(t)
	device, user := f.start()
	f.call(f.web, "ann", "", "POST", "/api/pair/deny", `{"user_code":"`+user+`"}`)
	if _, v := f.poll(device); v["error"] != "access_denied" {
		t.Fatal(v)
	}
	device, user = f.start()
	f.clock = f.clock.Add(codeLife + time.Second)
	if _, v := f.poll(device); v["error"] != "expired_token" {
		t.Fatal(v)
	}
	if code, _ := f.call(f.web, "ann", "", "GET", "/api/pair/"+user, ""); code != 404 {
		t.Fatal(code)
	}
	limited := false
	for range 20 {
		if code, _ := f.call(f.web, "bob", "", "GET", "/api/pair/BBBB-BBBB", ""); code == 429 {
			limited = true
		}
	}
	if !limited {
		t.Fatal("codes can be guessed without limit")
	}
}

func TestOnlyAdminsActForOthers(t *testing.T) {
	f := setup(t)
	f.call(f.web, "ann", "", "POST", "/api/media-servers?owner=bob", `{"kind":"emby","name":"x","url":"http://e"}`)
	var owner string
	if err := f.db.QueryRow("SELECT owner FROM media_servers").Scan(&owner); err != nil || owner != "ann" {
		t.Fatal(owner, err)
	}
}
