package pairing

import (
	"errors"
	"net/http"

	"github.com/CINR-IO/cinr/internal/livetv"
	"github.com/CINR-IO/cinr/internal/web"
)

// Public adds the routes TVs use. They do not take a web session: pairing is
// open, and everything else needs the TV's own token.
func (s *Service) Public(m *http.ServeMux) {
	m.HandleFunc("POST /api/tv/pair/start", web.Handler(s.start))
	m.HandleFunc("POST /api/tv/pair/token", s.token)

	handle := func(pattern string, fn func(w http.ResponseWriter, r *http.Request, d Device) (any, error)) {
		m.HandleFunc(pattern, web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
			d, err := s.device(r)
			if errors.Is(err, errUnpaired) {
				return nil, &web.Error{Status: http.StatusUnauthorized, Message: "Pair this TV again"}
			}
			if err != nil {
				return nil, err
			}
			return fn(w, r, d)
		}))
	}
	// playlist adds a route for one of the account's playlists.
	playlist := func(pattern string, fn func(w http.ResponseWriter, r *http.Request, owner string, id int64) (any, error)) {
		handle(pattern, func(w http.ResponseWriter, r *http.Request, d Device) (any, error) {
			if !s.liveTV() {
				return nil, web.NotFound("Live TV is switched off")
			}
			id, err := web.ID(r, "id")
			if err != nil {
				return nil, err
			}
			return fn(w, r, d.Owner, id)
		})
	}

	handle("GET /api/tv/config", s.config)
	handle("DELETE /api/tv/session", func(_ http.ResponseWriter, _ *http.Request, d Device) (any, error) {
		_, err := s.db.Exec("DELETE FROM devices WHERE id=?", d.ID)
		return nil, err
	})
	playlist("GET /api/tv/playlists/{id}/channels", func(_ http.ResponseWriter, _ *http.Request, owner string, id int64) (any, error) {
		return s.playlists.Channels(owner, id, false, true)
	})
	playlist("GET /api/tv/playlists/{id}/categories", func(_ http.ResponseWriter, _ *http.Request, owner string, id int64) (any, error) {
		return s.playlists.Categories(owner, id)
	})
	playlist("GET /api/tv/playlists/{id}/guide", func(_ http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		from, to := livetv.GuideWindow(r)
		return s.playlists.Guide(owner, id, from, to)
	})
	playlist("POST /api/tv/playlists/{id}/channels/{key}", func(w http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		var v struct {
			Favourite *bool `json:"favourite"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		return nil, s.playlists.EditChannel(owner, id, r.PathValue("key"), livetv.ChannelEdit{Favourite: v.Favourite})
	})
}

func (s *Service) liveTV() bool { return s.LiveTV == nil || s.LiveTV() }

// config is everything a TV needs after pairing and on each start.
func (s *Service) config(_ http.ResponseWriter, _ *http.Request, d Device) (any, error) {
	servers, err := s.servers(d.Owner)
	if err != nil {
		return nil, err
	}
	playlists := []livetv.Playlist{}
	if s.liveTV() {
		if playlists, err = s.playlists.List(d.Owner); err != nil {
			return nil, err
		}
		// The TV needs no details of the provider's account.
		for i := range playlists {
			playlists[i].Host, playlists[i].Username, playlists[i].Error = "", "", ""
		}
	}
	var series, movies bool
	if s.Catalogue != nil {
		series, movies = s.Catalogue()
	}
	return map[string]any{
		"account":       d.Owner,
		"device":        map[string]any{"id": d.ID, "name": d.Name},
		"playlists":     playlists,
		"media_servers": servers,
		"catalogue":     map[string]bool{"series": series, "movies": movies},
	}, nil
}
