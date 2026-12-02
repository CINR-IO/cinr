package indexer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtocols(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != "secret" {
			t.Error("key missing")
		}
		if r.URL.Query().Get("t") == "caps" {
			w.Write([]byte(`<caps><searching/></caps>`))
			return
		}
		if r.URL.Query().Get("cat") != "5000,5040" {
			t.Error("categories missing")
		}
		w.Write([]byte(`<rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel><item><title>Show.S01E01.1080p.WEB-DL</title><guid>abc</guid><enclosure url="https://indexer.test/get/abc" length="1024"/><torznab:attr name="seeders" value="7"/></item></channel></rss>`))
	}))
	defer s.Close()
	for _, p := range []string{"torrent", "usenet"} {
		c := Config{URL: s.URL, APIKey: "secret", Protocol: p, Categories: []int{5000, 5040}}
		if e := Test(context.Background(), c); e != nil {
			t.Fatal(e)
		}
		rs, e := Search(context.Background(), c, "Show")
		if e != nil || len(rs) != 1 || rs[0].Size != 1024 || rs[0].Seeders != 7 {
			t.Fatalf("%+v %v", rs, e)
		}
	}
}
func TestAPIError(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<error code="100" description="Incorrect API key"/>`))
	}))
	defer s.Close()
	if Test(context.Background(), Config{URL: s.URL, Protocol: "usenet"}) == nil {
		t.Fatal("API error accepted")
	}
}
