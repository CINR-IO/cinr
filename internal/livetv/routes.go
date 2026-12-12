package livetv

import (
	"net/http"
	"strings"
	"time"

	"github.com/CINR-IO/cinr/internal/auth"
	"github.com/CINR-IO/cinr/internal/web"
)

// Owner is the account a request acts for. An administrator may name another
// account with ?owner= to set things up for them.
func Owner(r *http.Request) string {
	user := auth.From(r)
	if other := r.URL.Query().Get("owner"); other != "" && user.Role == auth.Admin {
		return other
	}
	return user.Name
}

// GuideWindow reads ?hours=, from an hour ago.
func GuideWindow(r *http.Request) (from, to time.Time) {
	hours := 6
	if v := r.URL.Query().Get("hours"); v != "" {
		if d, err := time.ParseDuration(v + "h"); err == nil && d > 0 {
			hours = min(int(d/time.Hour), int(guideFuture/time.Hour))
		}
	}
	now := time.Now()
	return now.Add(-time.Hour), now.Add(time.Duration(hours) * time.Hour)
}

// Register adds the playlist routes.
func (s *Service) Register(m *http.ServeMux, audit func(string)) {
	handle := func(pattern string, fn func(w http.ResponseWriter, r *http.Request, owner string, id int64) (any, error)) {
		m.HandleFunc(pattern, web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
			id, err := web.ID(r, "id")
			if err != nil {
				return nil, err
			}
			return fn(w, r, Owner(r), id)
		}))
	}
	trusted := func(r *http.Request) bool { return auth.From(r).Role == auth.Admin }
	// Each of these downloads from a provider, so one account cannot loop them.
	downloads := web.NewLimiter(10, 30*time.Second)
	allow := func(r *http.Request) error {
		if !downloads.Allow(auth.From(r).Name) {
			return &web.Error{Status: http.StatusTooManyRequests, Message: "Wait a moment before loading again"}
		}
		return nil
	}
	m.HandleFunc("GET /api/playlists", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.List(Owner(r))
	}))
	m.HandleFunc("POST /api/playlists", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in Input
		if err := web.Decode(w, r, &in); err != nil {
			return nil, err
		}
		if err := allow(r); err != nil {
			return nil, err
		}
		p, err := s.Create(r.Context(), Owner(r), in, trusted(r))
		if err == nil {
			audit("playlist added for " + Owner(r))
		}
		return p, err
	}))
	handle("GET /api/playlists/{id}", func(_ http.ResponseWriter, _ *http.Request, owner string, id int64) (any, error) {
		return s.Get(owner, id)
	})
	handle("POST /api/playlists/{id}", func(w http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		var in Input
		if err := web.Decode(w, r, &in); err != nil {
			return nil, err
		}
		if err := allow(r); err != nil {
			return nil, err
		}
		return s.Update(r.Context(), owner, id, in, trusted(r))
	})
	handle("DELETE /api/playlists/{id}", func(_ http.ResponseWriter, _ *http.Request, owner string, id int64) (any, error) {
		if err := s.Delete(owner, id); err != nil {
			return nil, err
		}
		audit("playlist removed for " + owner)
		return nil, nil
	})
	handle("POST /api/playlists/{id}/refresh", func(_ http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		if _, err := s.Get(owner, id); err != nil {
			return nil, err
		}
		if err := allow(r); err != nil {
			return nil, err
		}
		if err := s.Refresh(r.Context(), id); err != nil {
			return nil, err
		}
		return s.Get(owner, id)
	})
	handle("GET /api/playlists/{id}/channels", func(_ http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		list, err := s.Channels(owner, id, true, false)
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		search, category, filtered := strings.ToLower(q.Get("q")), q.Get("category"), q.Has("category")
		out := []Channel{}
		for _, c := range list {
			if (!filtered || c.Category == category) && (search == "" || strings.Contains(strings.ToLower(c.Name), search)) {
				out = append(out, c)
			}
		}
		return out, nil
	})
	handle("GET /api/playlists/{id}/categories", func(_ http.ResponseWriter, _ *http.Request, owner string, id int64) (any, error) {
		return s.Categories(owner, id)
	})
	handle("POST /api/playlists/{id}/categories", func(w http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		var v struct {
			Name   string `json:"name"`
			Hidden bool   `json:"hidden"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		return nil, s.HideCategory(owner, id, v.Name, v.Hidden)
	})
	handle("POST /api/playlists/{id}/channels/{key}", func(w http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		var v ChannelEdit
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		return nil, s.EditChannel(owner, id, r.PathValue("key"), v)
	})
	handle("POST /api/playlists/{id}/channels/{key}/split", func(_ http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		return nil, s.Split(owner, id, r.PathValue("key"))
	})
	handle("POST /api/playlists/{id}/channels/{key}/automatic", func(_ http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		return nil, s.Automatic(owner, id, r.PathValue("key"))
	})
	handle("POST /api/playlists/{id}/merge", func(w http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		var v struct {
			Channels []string `json:"channels"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		return nil, s.Merge(owner, id, v.Channels)
	})
	handle("GET /api/playlists/{id}/guide", func(_ http.ResponseWriter, r *http.Request, owner string, id int64) (any, error) {
		from, to := GuideWindow(r)
		return s.Guide(owner, id, from, to)
	})
}
