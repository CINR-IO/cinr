package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/CINR-IO/cinr/internal/vpn/vpntest"
)

// The whole path: upload a location, put a playlist on it, pair a TV and play.
// The provider exists only on the far side of the tunnel, so anything that
// arrives went through it.
func TestPlayingThroughAVPN(t *testing.T) {
	var mu sync.Mutex
	from := map[string]string{}
	conf := vpntest.Start(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		from[r.URL.Path], _, _ = strings.Cut(r.RemoteAddr, ":")
		mu.Unlock()
		base := "http://" + vpntest.Address
		switch r.URL.Path {
		case "/list.m3u":
			io.WriteString(w, "#EXTM3U\n#EXTINF:-1 tvg-logo=\""+base+"/logo.png\",One HD\n"+base+"/live/secret-login/1.ts\n#EXTINF:-1,Two\n"+base+"/hls/index.m3u8\n")
		case "/hls/index.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			io.WriteString(w, "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"key.key\"\n#EXTINF:6,\nseg1.ts?auth=secret-login\n")
		case "/logo.png":
			// A hostile provider must not get a page onto CINR's address.
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "data of "+r.URL.Path)
		case "/live/secret-login/1.ts", "/hls/seg1.ts", "/hls/key.key":
			io.WriteString(w, "data of "+r.URL.Path)
		default:
			http.NotFound(w, r)
		}
	}))

	db, e := openDatabase(filepath.Join(t.TempDir(), "cinr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	handler, e := newServer(db, serverConfig{root: t.TempDir(), password: "a-long-admin-password", box: testBox(t)})
	if e != nil {
		t.Fatal(e)
	}
	s := testSite{t, handler}
	admin := s.signIn("admin", "a-long-admin-password")
	want := func(code int, token, method, path, body string) string {
		t.Helper()
		got, out := s.do(token, method, path, body)
		if got != code {
			t.Fatal(method, path, got, out)
		}
		return out
	}

	want(404, admin, "GET", "/api/vpn", "")
	want(204, admin, "PUT", "/api/modules/vpn", `{"mode":"builtin"}`)
	upload, _ := json.Marshal(map[string]string{"name": "Netherlands", "config": conf})
	location := s.field(want(200, admin, "POST", "/api/vpn", string(upload)), "id")

	want(204, admin, "POST", "/api/users", `{"name":"cara","password":"a-long-customer-password","role":"customer"}`)
	cara := s.signIn("cara", "a-long-customer-password")
	want(403, cara, "GET", "/api/vpn", "")
	want(403, cara, "POST", "/api/playlists", `{"name":"Mine","kind":"m3u","url":"http://203.0.113.1/list.m3u","vpn":`+location+`}`)

	body := want(200, admin, "POST", "/api/playlists?owner=cara", `{"name":"Away","kind":"m3u","url":"http://203.0.113.1/list.m3u","vpn":`+location+`}`)
	if s.field(body, "channels") != "2" || from["/list.m3u"] != "10.9.0.2" {
		t.Fatal("playlist not loaded through the tunnel", body, from)
	}
	playlist := s.field(body, "id")
	want(403, cara, "POST", "/api/playlists/"+playlist+"/vpn", `{"location":0}`)
	if out := want(409, admin, "DELETE", "/api/vpn/"+location, ""); !strings.Contains(out, "Away") {
		t.Fatal(out)
	}

	start := want(200, "", "POST", "/api/tv/pair/start", `{"name":"Lounge","platform":"tizen"}`)
	want(204, cara, "POST", "/api/pair/approve", `{"user_code":"`+s.field(start, "user_code")+`"}`)
	tv := s.field(want(200, "", "POST", "/api/tv/pair/token", `{"device_code":"`+s.field(start, "device_code")+`"}`), "access_token")

	channels := want(200, tv, "GET", "/api/tv/playlists/"+playlist+"/channels", "")
	if strings.Contains(channels, vpntest.Address) || strings.Contains(channels, "secret-login") {
		t.Fatal("the TV was given the provider's address", channels)
	}
	var list []struct {
		Name      string
		Logo      string
		Qualities []struct{ URL string }
	}
	if e := json.Unmarshal([]byte(channels), &list); e != nil || len(list) != 2 {
		t.Fatal(channels, e)
	}
	path := func(address string) string {
		t.Helper()
		u, e := url.Parse(address)
		if e != nil || u.Host != "example.com" || !strings.HasPrefix(u.Path, "/api/tv/stream/") {
			t.Fatal("not a relay link: ", address)
		}
		return u.Path
	}
	// A player sends no login: the link is enough.
	one := path(list[0].Qualities[0].URL)
	if !strings.HasSuffix(one, ".ts") || want(200, "", "GET", one, "") != "data of /live/secret-login/1.ts" {
		t.Fatal("stream not relayed", one)
	}
	logo := httptest.NewRecorder()
	handler.ServeHTTP(logo, httptest.NewRequest("GET", path(list[0].Logo), nil))
	if logo.Body.String() != "data of /logo.png" || logo.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(logo.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("logo not relayed safely", logo.Code, logo.Header())
	}
	two := path(list[1].Qualities[0].URL)
	manifest := want(200, "", "GET", two, "")
	if strings.Contains(manifest, "seg1") || strings.Contains(manifest, "secret-login") || strings.Contains(manifest, "key.key\"") {
		t.Fatal("playlist not rewritten", manifest)
	}
	lines := strings.Split(manifest, "\n")
	key := strings.Split(lines[1], `URI="`)[1]
	for _, child := range []string{strings.TrimSuffix(key, `"`), lines[len(lines)-1]} {
		base, _ := url.Parse(list[1].Qualities[0].URL)
		u, e := base.Parse(child)
		if e != nil || !strings.HasPrefix(want(200, "", "GET", u.Path, ""), "data of /hls/") {
			t.Fatal("part not relayed", child)
		}
	}
	for path, address := range from {
		if address != "10.9.0.2" {
			t.Fatal("fetched outside the tunnel", path, address)
		}
	}

	// A link cannot be altered or made up.
	bad := []byte(one)
	bad[len(bad)-10] ^= 1
	want(404, "", "GET", string(bad), "")
	want(404, "", "GET", "/api/tv/stream/nonsense.ts", "")

	// With the VPN off, streams stop. They do not go out directly.
	want(204, admin, "PUT", "/api/modules/vpn", `{"mode":"off"}`)
	want(409, "", "GET", one, "")
	want(204, admin, "PUT", "/api/modules/vpn", `{"mode":"builtin"}`)
	want(200, "", "GET", one, "")

	// Unlinking the TV ends its links.
	var devices []struct{ ID json.Number }
	if e := json.Unmarshal([]byte(want(200, cara, "GET", "/api/devices", "")), &devices); e != nil || len(devices) != 1 {
		t.Fatal(e)
	}
	want(204, cara, "DELETE", "/api/devices/"+devices[0].ID.String(), "")
	want(404, "", "GET", one, "")
}
