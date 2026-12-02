package download

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSAB(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("apikey") != "secret" {
			t.Error("key missing")
		}
		switch r.Form.Get("mode") {
		case "version":
			w.Write([]byte(`{"version":"4.5"}`))
		case "addurl":
			if r.Form.Get("cat") != "cinr" {
				t.Error("category missing")
			}
			w.Write([]byte(`{"status":true,"nzo_ids":["SAB_1"]}`))
		case "queue":
			w.Write([]byte(`{"queue":{"slots":[]}}`))
		case "history":
			w.Write([]byte(`{"history":{"slots":[{"nzo_id":"SAB_1","name":"movie","status":"Completed","storage":"/downloads/movie","category":"cinr"}]}}`))
		}
	}))
	defer s.Close()
	c, e := New(Config{URL: s.URL, Kind: "sabnzbd", APIKey: "secret", Category: "cinr"})
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	if e = c.Test(ctx); e != nil {
		t.Fatal(e)
	}
	id, e := c.Submit(ctx, "https://indexer.test/file.nzb", "movie")
	if e != nil || id != "SAB_1" {
		t.Fatal(id, e)
	}
	items, e := c.Items(ctx)
	if e != nil || len(items) != 1 || items[0].State != "completed" {
		t.Fatal(items, e)
	}
}
func TestQbit(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: "test", Path: "/"})
			w.Write([]byte("Ok."))
		case "/api/v2/app/version":
			if _, e := r.Cookie("SID"); e != nil {
				t.Error("session missing")
			}
			w.Write([]byte("v5"))
		case "/api/v2/torrents/add":
			w.Write([]byte("Ok."))
		case "/api/v2/torrents/info":
			w.Write([]byte(`[{"hash":"abc","name":"movie","state":"stalledUP","progress":1,"content_path":"/downloads/movie","category":"cinr"}]`))
		}
	}))
	defer s.Close()
	c, _ := New(Config{URL: s.URL, Kind: "qbittorrent", Category: "cinr"})
	ctx := context.Background()
	if e := c.Test(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e := c.Submit(ctx, "magnet:?xt=urn:btih:abc", "movie"); e != nil {
		t.Fatal(e)
	}
	items, e := c.Items(ctx)
	if e != nil || len(items) != 1 || items[0].State != "completed" {
		t.Fatal(items, e)
	}
}
