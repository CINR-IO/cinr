package arr

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"github.com/CINR-IO/cinr/internal/apps"
)

type fileRecord struct {
	Path    string `json:"relativePath"`
	Size    int64  `json:"size"`
	Quality struct {
		Quality struct {
			Name string `json:"name"`
		} `json:"quality"`
	} `json:"quality"`
}

func (f *fileRecord) file() *apps.File {
	if f == nil {
		return nil
	}
	return &apps.File{Path: f.Path, Size: f.Size, Quality: f.Quality.Quality.Name}
}

// Details reads one series with its episodes, or one film with its file.
func (a *media) Details(ctx context.Context, id string) (apps.Details, error) {
	out := apps.Details{Episodes: []apps.Episode{}}
	n, err := number(id)
	if err != nil {
		return out, err
	}
	var title struct {
		Overview   string      `json:"overview"`
		Path       string      `json:"path"`
		Size       int64       `json:"sizeOnDisk"`
		File       *fileRecord `json:"movieFile"`
		Statistics struct {
			Size int64 `json:"sizeOnDisk"`
		} `json:"statistics"`
	}
	if err := a.get(ctx, "/"+a.f.resource+"/"+strconv.Itoa(n), nil, &title); err != nil {
		return out, err
	}
	out.Overview, out.Path, out.Size = title.Overview, title.Path, max(title.Size, title.Statistics.Size)
	if a.f.resource == "movie" {
		out.File = title.File.file()
		return out, nil
	}
	var episodes []struct {
		ID        int         `json:"id"`
		Season    int         `json:"seasonNumber"`
		Number    int         `json:"episodeNumber"`
		Title     string      `json:"title"`
		AirDate   *time.Time  `json:"airDateUtc"`
		Monitored bool        `json:"monitored"`
		HasFile   bool        `json:"hasFile"`
		File      *fileRecord `json:"episodeFile"`
	}
	if err := a.get(ctx, "/episode", url.Values{"seriesId": {strconv.Itoa(n)}, "includeEpisodeFile": {"true"}}, &episodes); err != nil {
		return out, err
	}
	for _, e := range episodes {
		out.Episodes = append(out.Episodes, apps.Episode{ID: strconv.Itoa(e.ID), Season: e.Season, Number: e.Number, Title: e.Title,
			AirDate: e.AirDate, Monitored: e.Monitored, HasFile: e.HasFile, File: e.File.file()})
	}
	return out, nil
}

func numbers(ids []string) ([]int, error) {
	if len(ids) == 0 || len(ids) > 2000 {
		return nil, apps.Invalid("episode list")
	}
	out := make([]int, len(ids))
	for i, id := range ids {
		n, err := number(id)
		if err != nil {
			return nil, err
		}
		out[i] = n
	}
	return out, nil
}

var errNoEpisodes = errors.New("films have no episodes")

// SetEpisodesMonitored changes monitoring for some episodes.
func (a *media) SetEpisodesMonitored(ctx context.Context, ids []string, monitored bool) error {
	if a.f.resource != "series" {
		return errNoEpisodes
	}
	n, err := numbers(ids)
	if err != nil {
		return err
	}
	return a.do(ctx, "PUT", "/episode/monitor", nil, map[string]any{"episodeIds": n, "monitored": monitored}, nil)
}

// SearchEpisodes asks Sonarr to search for some episodes.
func (a *media) SearchEpisodes(ctx context.Context, ids []string) error {
	if a.f.resource != "series" {
		return errNoEpisodes
	}
	n, err := numbers(ids)
	if err != nil {
		return err
	}
	return a.command(ctx, map[string]any{"name": "EpisodeSearch", "episodeIds": n})
}

// SearchSeason asks Sonarr for a whole season, which can find season packs.
func (a *media) SearchSeason(ctx context.Context, id string, season int) error {
	if a.f.resource != "series" {
		return errNoEpisodes
	}
	n, err := number(id)
	if err != nil {
		return err
	}
	if season < 0 {
		return apps.Invalid("season")
	}
	return a.command(ctx, map[string]any{"name": "SeasonSearch", "seriesId": n, "seasonNumber": season})
}
