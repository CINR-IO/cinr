// Package quality parses release names and evaluates ordered quality profiles.
package quality

import (
	"regexp"
	"strings"
)

type Release struct {
	Title    string `json:"title"`
	Quality  string `json:"quality"`
	Season   int    `json:"season"`
	Episodes []int  `json:"episodes"`
	Year     string `json:"year"`
	// Pack marks a whole-season release, which names a season and no episode.
	Pack bool `json:"pack,omitempty"`
}

var episode = regexp.MustCompile(`(?i)s(\d{1,3})((?:e\d{1,4})(?:(?:-?e?)\d{1,4})*)`)
var nums = regexp.MustCompile(`\d+`)

// A year after the season marker means a film such as "Open Season 2".
var pack = regexp.MustCompile(`(?i)[. _\-\[(](?:s|season[. _\-]?)(\d{1,2})(?:[. _\-\])]|$)`)
var year = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
var resolution = regexp.MustCompile(`(?i)\b(720|1080|2160)p\b`)

func number(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
func Parse(name string) Release {
	r := Release{Title: name, Episodes: []int{}}
	if m := episode.FindStringSubmatchIndex(name); m != nil {
		r.Season = number(name[m[2]:m[3]])
		for _, s := range nums.FindAllString(name[m[4]:m[5]], -1) {
			r.Episodes = append(r.Episodes, number(s))
		}
		r.Title = name[:m[0]]
		if y := year.FindStringIndex(r.Title); y != nil {
			r.Year = r.Title[y[0]:y[1]]
			r.Title = r.Title[:y[0]]
		}
	} else if m := pack.FindStringSubmatchIndex(name); m != nil && !year.MatchString(name[m[1]:]) {
		r.Pack = true
		r.Season = number(name[m[2]:m[3]])
		r.Title = name[:m[0]]
		if y := year.FindStringIndex(r.Title); y != nil {
			r.Year = r.Title[y[0]:y[1]]
			r.Title = r.Title[:y[0]]
		}
	} else if p := year.FindStringIndex(name); p != nil {
		r.Year = name[p[0]:p[1]]
		r.Title = name[:p[0]]
	}
	r.Title = strings.Trim(strings.NewReplacer(".", " ", "_", " ").Replace(r.Title), " -[]()")
	n := strings.ToLower(name)
	source := ""
	switch {
	case strings.Contains(n, "remux"):
		source = "Remux"
	case strings.Contains(n, "bluray") || strings.Contains(n, "blu-ray") || strings.Contains(n, "bdrip"):
		source = "Bluray"
	case strings.Contains(n, "webrip") || strings.Contains(n, "web-rip"):
		source = "WEBRip"
	case strings.Contains(n, "web-dl") || strings.Contains(n, "webdl") || strings.Contains(n, "web."):
		source = "WEB-DL"
	case strings.Contains(n, "hdtv"):
		source = "HDTV"
	}
	if m := resolution.FindStringSubmatch(name); m != nil && source != "" {
		r.Quality = source + " " + m[1] + "p"
	}
	return r
}

type Format struct {
	Negate  bool   `json:"negate,omitempty"`
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
	Score   int    `json:"score"`
}
type Profile struct {
	ReviewRequired bool       `json:"review_required"`
	Qualities      []string   `json:"qualities"` // Ascending rank; adjacent qualities in a group share a rank.
	Groups         [][]string `json:"groups"`
	Upgrade        bool       `json:"upgrade"`
	Cutoff         string     `json:"cutoff"`
	MinMB          int        `json:"min_mb"`
	MaxMB          int        `json:"max_mb"` // zero means unlimited
	Formats        []Format   `json:"formats"`
	MinimumScore   int        `json:"minimum_score"`
}
type Decision struct {
	Accepted bool     `json:"accepted"`
	Score    int      `json:"score"`
	Reasons  []string `json:"reasons"`
	Quality  string   `json:"quality"`
}

func (p Profile) Rank(q string) int {
	for i, g := range p.Groups {
		for _, v := range g {
			if v == q {
				return i
			}
		}
	}
	if len(p.Groups) > 0 {
		return -1
	}
	for i, v := range p.Qualities {
		if v == q {
			return i
		}
	}
	return -1
}
func Evaluate(p Profile, name string, size int64, current string, currentScore int) Decision {
	q := Parse(name).Quality
	d := Decision{Quality: q, Reasons: []string{}}
	if p.ReviewRequired {
		d.Reasons = append(d.Reasons, "Migrated profile requires review before use")
	}
	rank := p.Rank(q)
	if rank < 0 {
		d.Reasons = append(d.Reasons, "Quality is not allowed or could not be parsed")
	}
	if size < 0 || float64(size) < float64(p.MinMB)*1024*1024 || (p.MaxMB > 0 && float64(size) > float64(p.MaxMB)*1024*1024) {
		d.Reasons = append(d.Reasons, "Release violates size limits")
	}
	for _, f := range p.Formats {
		re, e := regexp.Compile(f.Pattern)
		if e != nil {
			d.Reasons = append(d.Reasons, "Invalid custom format: "+f.Name)
			continue
		}
		if re.MatchString(name) != f.Negate {
			d.Score += f.Score
		}
	}
	if d.Score < p.MinimumScore {
		d.Reasons = append(d.Reasons, "Custom format score below minimum")
	}
	if current != "" {
		old := p.Rank(current)
		switch {
		case !p.Upgrade:
			d.Reasons = append(d.Reasons, "Upgrades disabled")
		case p.Rank(p.Cutoff) >= 0 && old >= p.Rank(p.Cutoff):
			d.Reasons = append(d.Reasons, "Cutoff already met")
		case rank < old || (rank == old && d.Score <= currentScore):
			d.Reasons = append(d.Reasons, "Not an upgrade")
		}
	}
	d.Accepted = len(d.Reasons) == 0
	return d
}

// Qualities lists every quality Parse can report, lowest first.
func Qualities() []string {
	out := []string{}
	for _, resolution := range []string{"720p", "1080p", "2160p"} {
		for _, source := range []string{"HDTV", "WEBRip", "WEB-DL", "Bluray", "Remux"} {
			out = append(out, source+" "+resolution)
		}
	}
	return out
}
