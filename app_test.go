package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

type testSite struct {
	t       *testing.T
	handler http.Handler
}

func (s testSite) do(token, method, path, body string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (s testSite) field(body, name string) string {
	var v map[string]any
	if e := json.Unmarshal([]byte(body), &v); e != nil || v[name] == nil {
		s.t.Fatal("no ", name, " in ", body)
	}
	return fmt.Sprint(v[name])
}

func (s testSite) signIn(name, password string) string {
	code, body := s.do("", "POST", "/api/auth/token", `{"username":"`+name+`","password":"`+password+`"}`)
	if code != 200 {
		s.t.Fatal(code, body)
	}
	return s.field(body, "token")
}

// The whole server: a customer adds a playlist, pairs a TV and plays from it.
func TestCustomerPlaylistToTV(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("#EXTM3U\n#EXTINF:-1 group-title=\"UK\",One HD\nhttp://stream.example/1.ts\n#EXTINF:-1 group-title=\"UK\",One SD\nhttp://stream.example/2.ts\n"))
	}))
	defer provider.Close()
	path := filepath.Join(t.TempDir(), "cinr.db")
	db, e := openDatabase(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	handler, e := newServer(db, serverConfig{root: t.TempDir(), password: "a-long-admin-password", box: testBox(t)})
	if e != nil {
		t.Fatal(e)
	}
	s := testSite{t, handler}

	if code, _ := s.do("", "GET", "/api/media?kind=movie", ""); code != 401 {
		t.Fatal(code)
	}
	admin := s.signIn("admin", "a-long-admin-password")
	if code, body := s.do(admin, "POST", "/api/users", `{"name":"cara","password":"a-long-customer-password","role":"customer"}`); code != 204 {
		t.Fatal(code, body)
	}
	cara := s.signIn("cara", "a-long-customer-password")
	if code, _ := s.do(cara, "GET", "/api/media?kind=movie", ""); code != 403 {
		t.Fatal("customer read the library", code)
	}

	// The test provider is local, so the administrator adds it for her.
	code, body := s.do(admin, "POST", "/api/playlists?owner=cara", `{"name":"Home","kind":"m3u","url":"`+provider.URL+`"}`)
	if code != 200 || s.field(body, "channels") != "1" {
		t.Fatal(code, body)
	}
	playlist := s.field(body, "id")

	code, body = s.do("", "POST", "/api/tv/pair/start", `{"name":"Lounge","platform":"tizen"}`)
	if code != 200 {
		t.Fatal(code, body)
	}
	device := s.field(body, "device_code")
	if code, out := s.do(cara, "POST", "/api/pair/approve", `{"user_code":"`+s.field(body, "user_code")+`"}`); code != 204 {
		t.Fatal(code, out)
	}
	code, body = s.do("", "POST", "/api/tv/pair/token", `{"device_code":"`+device+`"}`)
	if code != 200 {
		t.Fatal(code, body)
	}
	tv := s.field(body, "access_token")
	code, body = s.do(tv, "GET", "/api/tv/playlists/"+playlist+"/channels", "")
	if code != 200 || !strings.Contains(body, "http://stream.example/1.ts") || !strings.Contains(body, `"label":"SD"`) {
		t.Fatal(code, body)
	}
	// A TV token is not an account token.
	if code, _ := s.do(tv, "GET", "/api/me", ""); code != 401 {
		t.Fatal(code)
	}

	// Switching modules off hides their routes.
	for _, id := range []string{"series", "movies", "livetv"} {
		if code, out := s.do(admin, "PUT", "/api/modules/"+id, `{"mode":"off"}`); code != 204 {
			t.Fatal(code, out)
		}
	}
	for _, route := range []string{"/api/media?kind=movie", "/api/downloads", "/api/playlists", "/api/tv/playlists/" + playlist + "/channels"} {
		token := admin
		if strings.HasPrefix(route, "/api/tv/") {
			token = tv
		}
		if code, _ := s.do(token, "GET", route, ""); code != 404 {
			t.Fatal(route, "still on:", code)
		}
	}
	if code, out := s.do(admin, "GET", "/api/connections", ""); code != 200 {
		t.Fatal(code, out)
	}

	if code, out := s.do(admin, "DELETE", "/api/users/cara", ""); code != 204 {
		t.Fatal(code, out)
	}
	if code, _ := s.do(tv, "GET", "/api/tv/config", ""); code != 401 {
		t.Fatal("TV stayed paired after the account was removed", code)
	}
}

func TestRestoreSignsEverythingOut(t *testing.T) {
	db, e := openDatabase(filepath.Join(t.TempDir(), "cinr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	// An older backup has only sessions.
	db.Exec("CREATE TABLE account_sessions(token TEXT)")
	db.Exec("INSERT INTO account_sessions VALUES('x')")
	if e = signOutRestored(db); e != nil {
		t.Fatal(e)
	}
	db.Exec("CREATE TABLE devices(token TEXT)")
	db.Exec("INSERT INTO devices VALUES('x')")
	db.Exec("CREATE TABLE api_tokens(token TEXT)")
	db.Exec("INSERT INTO api_tokens VALUES('x')")
	if e = signOutRestored(db); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = db.QueryRow("SELECT (SELECT count(*) FROM devices)+(SELECT count(*) FROM api_tokens)+(SELECT count(*) FROM account_sessions)").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}
