package pairing

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CINR-IO/cinr/internal/livetv"
)

func TestTVFilmsAndSeries(t *testing.T) {
	f := setup(t)
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "#EXTM3U\n#EXTINF:-1 group-title=\"Films\",A Film\n%[1]s/movie/a.mp4\n#EXTINF:-1 group-title=\"Shows\",Show S01E01\n%[1]s/series/b.mp4\n", provider.URL)
	}))
	t.Cleanup(provider.Close)
	p, err := f.s.playlists.Create(context.Background(), "ann", livetv.Input{Name: "Home", Kind: livetv.M3U, URL: provider.URL}, true)
	if err != nil {
		t.Fatal(err)
	}
	device, user := f.start()
	f.call(f.web, "ann", "", "POST", "/api/pair/approve", `{"user_code":"`+user+`"}`)
	_, v := f.poll(device)
	token := v["access_token"].(string)

	base := fmt.Sprintf("/api/tv/playlists/%d", p.ID)
	get := func(path string) (int, map[string]any) {
		return f.call(f.tv, "", token, "GET", base+path, "")
	}
	if code, v := get("/library"); code != 200 || v["movies"].(map[string]any)["total"] != float64(1) {
		t.Fatal(code, v)
	}
	code, v := get("/movies?category=Films")
	if code != 200 || v["total"] != float64(1) {
		t.Fatal(code, v)
	}
	film := v["items"].([]any)[0].(map[string]any)["id"].(string)
	if code, v := get("/movies/" + film); code != 200 || v["url"] != provider.URL+"/movie/a.mp4" {
		t.Fatal(code, v)
	}
	_, v = get("/series")
	show := v["items"].([]any)[0].(map[string]any)["id"].(string)
	code, v = get("/series/" + show)
	if code != 200 || len(v["episodes"].([]any)) != 1 {
		t.Fatal(code, v)
	}
	body := `{"kind":"movie","item":"` + film + `","position":90,"duration":600}`
	if code, v := f.call(f.tv, "", token, "POST", base+"/watching", body); code != 204 {
		t.Fatal(code, v)
	}
	if _, v := get("/movies/" + film); v["position"] != float64(90) {
		t.Fatal(v)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", base+"/watching", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	f.tv.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"A Film"`) {
		t.Fatal(w.Code, w.Body)
	}
	// Without a TV token nothing is shown.
	if code, _ := f.call(f.tv, "", "", "GET", base+"/movies", ""); code != 401 {
		t.Fatal(code)
	}
}
