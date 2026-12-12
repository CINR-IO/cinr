package quality

import "testing"

func TestParseAndDecisions(t *testing.T) {
	r := Parse("Example.Show.S02E03E04.1080p.WEB-DL.x265")
	if r.Title != "Example Show" || r.Season != 2 || len(r.Episodes) != 2 || r.Episodes[1] != 4 || r.Quality != "WEB-DL 1080p" {
		t.Fatalf("%+v", r)
	}
	p := Profile{Qualities: []string{"HDTV 720p", "WEB-DL 1080p"}, Upgrade: true, Cutoff: "WEB-DL 1080p", MaxMB: 5000, Formats: []Format{{Name: "HEVC", Pattern: "(?i)x265", Score: 10}}}
	if d := Evaluate(p, "Show.S02E03.1080p.WEB-DL.x265", 1<<30, "HDTV 720p", 0); !d.Accepted || d.Score != 10 {
		t.Fatal(d)
	}
	for _, x := range []struct {
		name, current string
		size          int64
	}{{"Show.S02E03.1080p.WEB-DL", "WEB-DL 1080p", 1 << 30}, {"Show.S02E03.1080p.WEB-DL", "", 6 << 30}, {"Show.S02E03.CAM", "", 1 << 30}} {
		if d := Evaluate(p, x.name, x.size, x.current, 0); d.Accepted {
			t.Fatal(d)
		}
	}
}
func TestGroupedQuality(t *testing.T) {
	p := Profile{Groups: [][]string{{"WEBRip 1080p", "WEB-DL 1080p"}}, Upgrade: true}
	if Evaluate(p, "Show.1080p.WEB-DL", 1, "WEBRip 1080p", 0).Accepted {
		t.Fatal("equal quality must not duplicate")
	}
}
func TestCustomFormatNegationAndReview(t *testing.T) {
	p := Profile{Qualities: []string{"WEB-DL 1080p"}, Formats: []Format{{Name: "No HEVC", Pattern: "(?i)x265", Score: 10, Negate: true}}}
	if d := Evaluate(p, "Film.2025.1080p.WEB-DL.x264", 100, "", 0); !d.Accepted || d.Score != 10 {
		t.Fatal(d)
	}
	p.ReviewRequired = true
	if Evaluate(p, "Film.2025.1080p.WEB-DL.x264", 100, "", 0).Accepted {
		t.Fatal("unreviewed profile accepted")
	}
}
func TestSeriesYearAndEpisodeRanges(t *testing.T) {
	r := Parse("Example.Show.2023.S01E01-E02.1080p.WEB-DL")
	if r.Title != "Example Show" || r.Year != "2023" || len(r.Episodes) != 2 || r.Episodes[1] != 2 {
		t.Fatal(r)
	}
}

func TestSeasonPacks(t *testing.T) {
	for _, name := range []string{"Example.Show.S02.1080p.WEB-DL", "Example Show Season 2 1080p WEB-DL", "Example.Show.2023.S02.1080p.WEB-DL"} {
		r := Parse(name)
		if !r.Pack || r.Season != 2 || r.Title != "Example Show" || len(r.Episodes) != 0 || r.Quality != "WEB-DL 1080p" {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	for _, name := range []string{"Example.Show.S02E01.1080p.WEB-DL", "Example.Film.2025.1080p.WEB-DL", "S2.2025.1080p.WEB-DL", "Open.Season.2.2008.1080p.WEB-DL"} {
		if Parse(name).Pack {
			t.Fatalf("%s is not a season pack", name)
		}
	}
}
