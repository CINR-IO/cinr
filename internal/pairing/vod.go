package pairing

// Films and series for a paired TV.

import (
	"net/http"
	"strconv"

	"github.com/CINR-IO/cinr/internal/livetv"
	"github.com/CINR-IO/cinr/internal/web"
)

type playlistRoute func(pattern string, fn func(w http.ResponseWriter, r *http.Request, d Device, id int64) (any, error))

// relay turns a provider's address into one through CINR, for VPN playlists.
func (s *Service) relay(r *http.Request, d Device, id int64) func(string) string {
	return func(upstream string) string {
		if s.Relay == nil || upstream == "" {
			return ""
		}
		return s.Relay(s.address(r), d.ID, id, upstream)
	}
}

// through returns how a TV should reach a playlist's addresses: unchanged, or
// through CINR when the playlist uses a VPN.
func (s *Service) through(r *http.Request, d Device, id int64) (func(string) string, error) {
	p, err := s.playlists.Get(d.Owner, id)
	if err != nil {
		return nil, err
	}
	if p.VPN == 0 {
		return func(upstream string) string { return upstream }, nil
	}
	return s.relay(r, d, id), nil
}

func (s *Service) onDemand(playlist playlistRoute) {
	playlist("GET /api/tv/playlists/{id}/library", func(_ http.ResponseWriter, _ *http.Request, d Device, id int64) (any, error) {
		return s.playlists.Library(d.Owner, id)
	})
	for path, kind := range map[string]string{"movies": livetv.Movie, "series": livetv.Series} {
		playlist("GET /api/tv/playlists/{id}/"+path, func(_ http.ResponseWriter, r *http.Request, d Device, id int64) (any, error) {
			q := r.URL.Query()
			want := livetv.Query{Search: q.Get("q"), Newest: q.Get("sort") == "newest"}
			if q.Has("category") {
				category := q.Get("category")
				want.Category = &category
			}
			want.Offset, _ = strconv.Atoi(q.Get("offset"))
			want.Limit, _ = strconv.Atoi(q.Get("limit"))
			page, err := s.playlists.Titles(d.Owner, id, kind, want)
			if err != nil {
				return nil, err
			}
			address, err := s.through(r, d, id)
			if err != nil {
				return nil, err
			}
			for i := range page.Items {
				page.Items[i].Poster = address(page.Items[i].Poster)
			}
			return page, nil
		})
	}
	playlist("GET /api/tv/playlists/{id}/movies/{item}", func(_ http.ResponseWriter, r *http.Request, d Device, id int64) (any, error) {
		address, err := s.through(r, d, id)
		if err != nil {
			return nil, err
		}
		film, err := s.playlists.Film(r.Context(), d.Owner, id, r.PathValue("item"))
		if err != nil {
			return nil, err
		}
		film.Poster, film.URL = address(film.Poster), address(film.URL)
		return film, nil
	})
	playlist("GET /api/tv/playlists/{id}/series/{item}", func(_ http.ResponseWriter, r *http.Request, d Device, id int64) (any, error) {
		address, err := s.through(r, d, id)
		if err != nil {
			return nil, err
		}
		show, err := s.playlists.Show(r.Context(), d.Owner, id, r.PathValue("item"))
		if err != nil {
			return nil, err
		}
		show.Poster = address(show.Poster)
		for i := range show.Episodes {
			show.Episodes[i].URL = address(show.Episodes[i].URL)
		}
		return show, nil
	})
	playlist("GET /api/tv/playlists/{id}/watching", func(_ http.ResponseWriter, r *http.Request, d Device, id int64) (any, error) {
		list, err := s.playlists.Watching(d.Owner, id)
		if err != nil {
			return nil, err
		}
		address, err := s.through(r, d, id)
		if err != nil {
			return nil, err
		}
		for i := range list {
			list[i].Poster = address(list[i].Poster)
		}
		return list, nil
	})
	playlist("POST /api/tv/playlists/{id}/watching", func(w http.ResponseWriter, r *http.Request, d Device, id int64) (any, error) {
		var v livetv.Progress
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		return nil, s.playlists.SaveProgress(d.Owner, id, v)
	})
}
