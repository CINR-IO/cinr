package livetv

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/CINR-IO/cinr/internal/secrets"
)

var ctx = context.Background()

func service(t *testing.T) (*Service, *sql.DB) {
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
	s, err := New(db, box)
	if err != nil {
		t.Fatal(err)
	}
	return s, db
}

func listings(now time.Time) []byte {
	at := func(d time.Duration) string { return now.Add(d).UTC().Format("20060102150405 +0000") }
	xml := fmt.Sprintf(`<?xml version="1.0"?><tv><channel id="Sports.uk"/>
<programme start="%s" stop="%s" channel="Sports.uk"><title>Match</title><desc>Live</desc></programme>
<programme start="%s" stop="%s" channel="other"><title>Unused</title></programme>
<programme start="%s" stop="%s" channel="Sports.uk"><title>Old</title></programme></tv>`,
		at(-time.Hour), at(time.Hour), at(0), at(time.Hour), at(-48*time.Hour), at(-47*time.Hour))
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	z.Write([]byte(xml))
	z.Close()
	return buf.Bytes()
}

const list = `#EXTM3U url-tvg="%s/guide.xml.gz"
#EXTINF:-1 tvg-id="Sports.uk" tvg-logo="http://logo/s.png" group-title="Sports",Sky Sports Football FHD
%s/live/a.ts?token=secret-token
#EXTINF:-1 tvg-id="Sports.uk" group-title="Sports",Sky Sports Football HD
%s/live/b.ts
#EXTINF:-1 tvg-id="Sports.uk" group-title="Sports",Sky Sports Football SD
%s/live/c.ts
#EXTINF:-1 group-title="News, UK",News
%s/live/d.ts
#EXTINF:-1 group-title="Films",A Film
%s/movie/e.mkv
`

func provider(t *testing.T) *httptest.Server {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := server.URL
		switch {
		case r.URL.Path == "/list.m3u":
			fmt.Fprintf(w, list, base, base, base, base, base, base)
		case r.URL.Path == "/moved":
			http.Redirect(w, r, "/list.m3u", http.StatusFound)
		case r.URL.Path == "/guide.xml.gz" || r.URL.Path == "/xmltv.php":
			w.Write(listings(time.Now()))
		case r.URL.Path == "/player_api.php" && r.URL.Query().Get("password") != "pw":
			w.Write([]byte(`{"user_info":{"auth":0}}`))
		case r.URL.Path == "/player_api.php" && r.URL.Query().Get("action") == "":
			w.Write([]byte(`{"user_info":{"auth":1,"status":"Active","max_connections":"2"}}`))
		case r.URL.Query().Get("action") == "get_live_categories":
			w.Write([]byte(`[{"category_id":"1","category_name":"Sports"}]`))
		case r.URL.Query().Get("action") == "get_live_streams":
			w.Write([]byte(`[{"name":"One HD","stream_id":10,"category_id":1,"epg_channel_id":"Sports.uk"},{"name":"One SD","stream_id":"11","category_id":"1"}]`))
		case r.URL.Query().Get("action") == "get_vod_categories":
			w.Write([]byte(`[{"category_id":"5","category_name":"Drama"}]`))
		case r.URL.Query().Get("action") == "get_vod_streams":
			w.Write([]byte(`[{"name":"Old One (1999)","stream_id":20,"category_id":"5","added":"100","rating":"6.4","container_extension":"mkv"},{"name":"New One","stream_id":21,"category_id":5,"added":200,"rating":0,"stream_icon":"http://img/new.jpg"}]`))
		case r.URL.Query().Get("action") == "get_vod_info":
			w.Write([]byte(`{"info":{"plot":"A story.","genre":"Drama","duration_secs":5400,"releasedate":"2001-02-03"}}`))
		case r.URL.Query().Get("action") == "get_series_categories":
			w.Write([]byte(`[{"category_id":"9","category_name":"Crime"}]`))
		case r.URL.Query().Get("action") == "get_series":
			w.Write([]byte(`[{"name":"The Harbour","series_id":30,"category_id":"9","releaseDate":"2020-01-01","cover":"http://img/h.jpg"}]`))
		case r.URL.Query().Get("action") == "get_series_info":
			w.Write([]byte(`{"info":[],"episodes":{"2":[{"id":"303","episode_num":1,"title":"The Harbour - S02E01 - Return","container_extension":"mp4","info":[]}],"1":[{"id":"302","episode_num":"2","title":"Second","season":1,"info":{"duration_secs":1800}},{"id":"301","episode_num":1,"title":"First","season":1,"container_extension":"MKV"}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestM3UPlaylist(t *testing.T) {
	s, db := service(t)
	server := provider(t)
	p, err := s.Create(ctx, "ann", Input{Name: "Home", Kind: M3U, URL: server.URL + "/moved"}, true)
	if err != nil || p.Error != "" || p.Channels != 2 || p.Streams != 4 || !p.HasGuide {
		t.Fatalf("%+v %v", p, err)
	}
	var stored string
	if err := db.QueryRow("SELECT source||streams||choices FROM playlists").Scan(&stored); err != nil || strings.Contains(stored, "secret-token") || strings.Contains(stored, "127.0.0.1") {
		t.Fatal("addresses stored in the clear", err)
	}
	list, err := s.Channels("ann", p.ID, false, false)
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	football := list[0]
	if football.Name != "Sky Sports Football" || len(football.Qualities) != 3 || football.Qualities[0].Label != "FHD" || football.Qualities[0].URL != "" || list[1].Category != "News, UK" {
		t.Fatalf("%+v", list)
	}
	withURLs, err := s.Channels("ann", p.ID, false, true)
	if err != nil || !strings.HasSuffix(withURLs[0].Qualities[0].URL, "/live/a.ts?token=secret-token") {
		t.Fatal(withURLs, err)
	}
	guide, err := s.Guide("ann", p.ID, time.Now(), time.Now().Add(time.Hour))
	if err != nil || len(guide) != 1 || len(guide["sports.uk"]) != 1 || guide["sports.uk"][0].Title != "Match" {
		t.Fatal(guide, err)
	}

	// Another account sees nothing.
	if _, err := s.Channels("bob", p.ID, true, true); err == nil {
		t.Fatal("read someone else's playlist")
	}
	if err := s.Delete("bob", p.ID); err == nil {
		t.Fatal("deleted someone else's playlist")
	}

	yes, name := true, "My football"
	if err := s.EditChannel("ann", p.ID, football.Key, ChannelEdit{Favourite: &yes, Name: &name}); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = s.Channels("ann", p.ID, false, false)
	if list[0].Name != name || !list[0].Favourite {
		t.Fatal("choices lost on refresh", list[0])
	}

	// Separate, then join again; the favourite follows the first version.
	if err := s.Split("ann", p.ID, football.Key); err != nil {
		t.Fatal(err)
	}
	list, _ = s.Channels("ann", p.ID, false, false)
	if len(list) != 4 || !list[0].Favourite {
		t.Fatalf("%+v", list)
	}
	if err := s.Merge("ann", p.ID, []string{list[0].Key, list[1].Key}); err != nil {
		t.Fatal(err)
	}
	list, _ = s.Channels("ann", p.ID, false, false)
	if len(list) != 3 || len(list[0].Qualities) != 2 || !list[0].Favourite {
		t.Fatalf("%+v", list)
	}
	if got, _ := s.Get("ann", p.ID); got.Channels != 3 {
		t.Fatal("count not updated", got.Channels)
	}

	if err := s.HideCategory("ann", p.ID, "News, UK", true); err != nil {
		t.Fatal(err)
	}
	list, _ = s.Channels("ann", p.ID, false, false)
	categories, _ := s.Categories("ann", p.ID)
	if len(list) != 2 || len(categories) != 2 || !categories[1].Hidden {
		t.Fatal(list, categories)
	}
}

func TestXtreamPlaylist(t *testing.T) {
	s, _ := service(t)
	server := provider(t)
	// A pasted get.php link is reduced to the server.
	in := Input{Name: "IPTV", Kind: Xtream, URL: server.URL + "/get.php?username=x", Username: "u ser", Password: "pw"}
	p, err := s.Create(ctx, "ann", in, true)
	if err != nil || p.Error != "" || p.Channels != 1 || p.MaxConnections != 2 || p.Username != "u ser" {
		t.Fatalf("%+v %v", p, err)
	}
	list, err := s.Channels("ann", p.ID, false, true)
	if err != nil || list[0].Qualities[0].URL != server.URL+"/live/u%20ser/pw/10.ts" {
		t.Fatal(list, err)
	}
	// A wrong password is reported and the old channels stay.
	p, err = s.Update(ctx, "ann", p.ID, Input{Password: "wrong"}, true)
	if err != nil || p.Error == "" || p.Channels != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := s.Update(ctx, "ann", p.ID, Input{URL: "http://elsewhere.example"}, true); err == nil {
		t.Fatal("kept the password for a new server")
	}
}

func TestUntrustedAddressesMustBePublic(t *testing.T) {
	s, _ := service(t)
	server := provider(t)
	p, err := s.Create(ctx, "bob", Input{Name: "Local", Kind: M3U, URL: server.URL + "/list.m3u"}, false)
	if err != nil || p.Error == "" || p.Channels != 0 {
		t.Fatalf("a customer reached a local address: %+v %v", p, err)
	}
}

func TestLimitsAndBadInput(t *testing.T) {
	s, _ := service(t)
	for _, in := range []Input{
		{Kind: M3U, URL: "http://a.example"},
		{Name: "x", Kind: "other", URL: "http://a.example"},
		{Name: "x", Kind: M3U, URL: "file:///etc/passwd"},
		{Name: "x", Kind: Xtream, URL: "http://a.example"},
		{Name: "x", Kind: M3U, URL: "http://a.example", Format: "exe"},
	} {
		if _, err := s.Create(ctx, "ann", in, false); err == nil {
			t.Fatalf("saved %+v", in)
		}
	}
	for i := range maxPlaylists + 1 {
		_, err := s.Create(ctx, "ann", Input{Name: "x", Kind: M3U, URL: "http://127.0.0.1:1/x"}, false)
		if (err != nil) != (i == maxPlaylists) {
			t.Fatal(i, err)
		}
	}
}
