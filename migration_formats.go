package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/CINR-IO/cinr/internal/quality"
	"regexp"
	"strings"
)

func translateArrFormat(raw json.RawMessage, id, score int) (quality.Format, error) {
	var formats []struct {
		ID             int
		Name           string
		Specifications []struct {
			Implementation string
			Negate         bool
			Fields         []struct {
				Name  string
				Value json.RawMessage
			}
		}
	}
	if e := json.Unmarshal(raw, &formats); e != nil {
		return quality.Format{}, e
	}
	for _, f := range formats {
		if f.ID != id {
			continue
		}
		if len(f.Specifications) != 1 || f.Specifications[0].Implementation != "ReleaseTitleSpecification" {
			return quality.Format{}, errors.New("Custom format requires condition review: " + f.Name)
		}
		spec := f.Specifications[0]
		for _, field := range spec.Fields {
			if field.Name != "value" {
				continue
			}
			var pattern string
			if json.Unmarshal(field.Value, &pattern) != nil {
				return quality.Format{}, errors.New("Invalid custom format expression")
			}
			if _, e := regexp.Compile(pattern); e != nil {
				return quality.Format{}, errors.New("Custom format uses an unsupported expression: " + f.Name)
			}
			return quality.Format{Name: f.Name, Pattern: pattern, Score: score, Negate: spec.Negate}, nil
		}
		return quality.Format{}, errors.New("Custom format value missing: " + f.Name)
	}
	return quality.Format{}, errors.New("Referenced custom format missing")
}
func translateArrNaming(db *sql.DB, source string, raw json.RawMessage) (namingSettings, string) {
	n := loadNaming(db)
	var input struct {
		StandardMovieFormat   string
		MovieFolderFormat     string
		StandardEpisodeFormat string
		SeriesFolderFormat    string
		SeasonFolderFormat    string
	}
	if json.Unmarshal(raw, &input) != nil {
		return n, "Naming settings require review"
	}
	convert := func(s string) string {
		return strings.NewReplacer("{Movie Title}", "{Title}", "{Series Title}", "{Title}", "{Release Year}", "{Year}", "{season:00}", "{Season:00}", "{episode:00}", "{Episode:00}", "{Episode Title}", "{EpisodeTitle}", "{Quality Full}", "{Quality}").Replace(s)
	}
	if source == "radarr" {
		if input.StandardMovieFormat != "" {
			n.MovieFile = convert(input.StandardMovieFormat)
		}
		if input.MovieFolderFormat != "" {
			n.MovieFolder = convert(input.MovieFolderFormat)
		}
	} else {
		if input.StandardEpisodeFormat != "" {
			n.EpisodeFile = convert(input.StandardEpisodeFormat)
		}
		if input.SeriesFolderFormat != "" {
			n.SeriesFolder = convert(input.SeriesFolderFormat)
		}
		if input.SeasonFolderFormat != "" {
			n.SeasonFolder = convert(input.SeasonFolderFormat)
		}
	}
	for _, kind := range []string{"movie", "tv"} {
		if _, e := mediaDestination(n, Title{Kind: kind, Name: "Example", EpisodeName: "Episode", Year: "2025", Path: "/data", TMDB: 1}, 1, 1, "WEB-DL 1080p", ".mkv"); e != nil {
			return n, "Source naming tokens require manual adaptation; originals preserved"
		}
	}
	return n, ""
}
