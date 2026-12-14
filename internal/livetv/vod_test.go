package livetv

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestXtreamFilmsAndSeries(t *testing.T) {
	s, db := service(t)
	server := provider(t)
	p, err := s.Create(ctx, "ann", Input{Name: "IPTV", Kind: Xtream, URL: server.URL, Username: "u", Password: "pw"}, true)
	if err != nil || p.Error != "" || p.Movies != 2 || p.Series != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	var stored string
	if err := db.QueryRow("SELECT vod FROM playlists").Scan(&stored); err != nil || stored == "" || strings.Contains(stored, "Harbour") {
		t.Fatal("films and series stored in the clear", err)
	}
	library, err := s.Library("ann", p.ID)
	if err != nil || library.Movies.Total != 2 || library.Movies.Categories[0] != (Shelf{"Drama", 2}) || library.Series.Categories[0] != (Shelf{"Crime", 1}) {
		t.Fatalf("%+v %v", library, err)
	}
	page, err := s.Titles("ann", p.ID, Movie, Query{Newest: true, Limit: 1})
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.Items[0].Name != "New One" {
		t.Fatalf("%+v %v", page, err)
	}
	page, _ = s.Titles("ann", p.ID, Movie, Query{Search: "old"})
	if page.Total != 1 || page.Items[0].Year != "1999" || page.Items[0].Rating != "6.4" {
		t.Fatalf("%+v", page)
	}
	film, err := s.Film(ctx, "ann", p.ID, "20")
	if err != nil || film.URL != server.URL+"/movie/u/pw/20.mkv" || film.Plot != "A story." || film.Duration != 5400 || film.Position != 0 {
		t.Fatalf("%+v %v", film, err)
	}
	show, err := s.Show(ctx, "ann", p.ID, "30")
	if err != nil || len(show.Episodes) != 3 || show.Next != "" {
		t.Fatalf("%+v %v", show, err)
	}
	first, last := show.Episodes[0], show.Episodes[2]
	if first.ID != "301" || first.URL != server.URL+"/series/u/pw/301.mkv" || last.Season != 2 || last.Name != "Return" || show.Year != "2020" {
		t.Fatalf("%+v", show)
	}

	// Watching is kept per account, and a finished episode moves on.
	if err := s.SaveProgress("ann", p.ID, Progress{Kind: Movie, Item: "20", Position: 600, Duration: 5400}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveProgress("ann", p.ID, Progress{Kind: Series, Item: "30", Episode: "301", Position: 1790, Duration: 1800}); err != nil {
		t.Fatal(err)
	}
	film, _ = s.Film(ctx, "ann", p.ID, "20")
	show, _ = s.Show(ctx, "ann", p.ID, "30")
	if film.Position != 600 || !show.Episodes[0].Watched || show.Next != "302" {
		t.Fatalf("%+v %+v", film, show)
	}
	list, err := s.Watching("ann", p.ID)
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	// A finished film leaves the list.
	if err := s.SaveProgress("ann", p.ID, Progress{Kind: Movie, Item: "20", Position: 5300, Duration: 5400}); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.Watching("ann", p.ID); len(list) != 1 || list[0].Kind != Series || list[0].Name != "The Harbour" {
		t.Fatalf("%+v", list)
	}
	for _, bad := range []Progress{
		{Kind: "live", Item: "20"},
		{Kind: Movie, Item: "none"},
		{Kind: Movie, Item: "20", Position: -1},
		{Kind: Series, Item: "30"},
	} {
		if err := s.SaveProgress("ann", p.ID, bad); err == nil {
			t.Fatalf("saved %+v", bad)
		}
	}
	// Another account sees nothing.
	if _, err := s.Film(ctx, "bob", p.ID, "20"); err == nil {
		t.Fatal("read someone else's film")
	}
	if _, err := s.Titles("bob", p.ID, Movie, Query{}); err == nil {
		t.Fatal("listed someone else's films")
	}
	if err := s.Delete("ann", p.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := db.QueryRow("SELECT count(*) FROM watching").Scan(&left); err != nil || left != 0 {
		t.Fatal(left, err)
	}
}

func TestM3UFilmsAndSeries(t *testing.T) {
	s, _ := service(t)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "#EXTM3U\n")
		for _, line := range [][3]string{
			{"Films", "A Film (2001)", "/movie/u/pw/1.mkv"},
			{"Shows", "Night Ferry S01E02 Second", "/series/u/pw/3.mp4"},
			{"Shows", "Night Ferry S01 E01", "/series/u/pw/2.mp4"},
			{"Shows", "Night Ferry - S02E01", "/series/u/pw/4.mp4"},
			{"Extras", "Loose Part", "/series/u/pw/5.mp4"},
		} {
			fmt.Fprintf(w, "#EXTINF:-1 group-title=\"%s\",%s\n%s%s\n", line[0], line[1], server.URL, line[2])
		}
	}))
	t.Cleanup(server.Close)
	// A list with no live channels is still a playlist.
	p, err := s.Create(ctx, "ann", Input{Name: "Films", Kind: M3U, URL: server.URL}, true)
	if err != nil || p.Error != "" || p.Channels != 0 || p.Movies != 1 || p.Series != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	films, _ := s.Titles("ann", p.ID, Movie, Query{})
	film, err := s.Film(ctx, "ann", p.ID, films.Items[0].ID)
	if err != nil || film.Year != "2001" || film.URL != server.URL+"/movie/u/pw/1.mkv" {
		t.Fatalf("%+v %v", film, err)
	}
	category := "Shows"
	shows, _ := s.Titles("ann", p.ID, Series, Query{Category: &category})
	if shows.Total != 1 || shows.Items[0].Name != "Night Ferry" {
		t.Fatalf("%+v", shows)
	}
	show, err := s.Show(ctx, "ann", p.ID, shows.Items[0].ID)
	if err != nil || len(show.Episodes) != 3 || show.Episodes[0].Number != 1 || show.Episodes[1].Name != "Second" || show.Episodes[2].Season != 2 {
		t.Fatalf("%+v %v", show, err)
	}
}
