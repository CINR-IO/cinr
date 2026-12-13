package connections

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/web"
)

// Register adds the connection and app routes. The auth layer limits them to
// administrators.
func (s *Store) Register(m *http.ServeMux, audit func(string)) {
	m.HandleFunc("GET /api/apps", web.Handler(s.listApps))
	m.HandleFunc("GET /api/connections", web.Handler(func(http.ResponseWriter, *http.Request) (any, error) {
		list, err := s.List()
		for i := range list {
			list[i] = list[i].Public()
		}
		return list, err
	}))
	m.HandleFunc("POST /api/connections", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var c Connection
		if err := web.Decode(w, r, &c); err != nil {
			return nil, err
		}
		id, err := s.Save(c)
		if err != nil {
			return nil, err
		}
		audit("connection saved: " + c.Name)
		return map[string]int64{"id": id}, nil
	}))
	m.HandleFunc("DELETE /api/connections/{id}", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		id, err := web.ID(r, "id")
		if err != nil {
			return nil, err
		}
		if err := s.Delete(id); err != nil {
			return nil, err
		}
		audit("connection removed")
		return nil, nil
	}))
	m.HandleFunc("GET /api/dashboard", web.Handler(s.dashboard))

	// handle looks up the connection, checks it can do what the route needs and
	// reports errors from the app as a bad gateway.
	handle := func(pattern string, fn func(w http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error)) {
		m.HandleFunc(pattern, web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
			id, err := web.ID(r, "id")
			if err != nil {
				return nil, err
			}
			app, c, err := s.Client(id)
			if err != nil {
				return nil, err
			}
			v, err := fn(w, r, app, c)
			return v, classify(err)
		}))
	}
	changed := func(c Connection, what string) { audit(what + " in " + c.Name) }

	handle("POST /api/connections/{id}/test", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		return app.Test(r.Context())
	})
	handle("GET /api/connections/{id}/library", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Library)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.Library(r.Context())
	})
	handle("GET /api/connections/{id}/lookup", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Lookup)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		term := r.URL.Query().Get("q")
		if term == "" || len(term) > 200 {
			return nil, web.BadRequest("Enter something to search for")
		}
		return a.Lookup(r.Context(), term)
	})
	handle("GET /api/connections/{id}/options", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Adder)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.Options(r.Context())
	})
	handle("POST /api/connections/{id}/items", func(w http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error) {
		a, ok := app.(apps.Adder)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		var v apps.AddRequest
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		if err := a.Add(r.Context(), v); err != nil {
			return nil, err
		}
		changed(c, "title added")
		return nil, nil
	})
	handle("POST /api/connections/{id}/items/{item}/monitored", func(w http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error) {
		a, ok := app.(apps.Monitor)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		var v struct {
			Monitored *bool `json:"monitored"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		if v.Monitored == nil {
			return nil, web.BadRequest("Say whether to monitor")
		}
		if err := a.SetMonitored(r.Context(), r.PathValue("item"), *v.Monitored); err != nil {
			return nil, err
		}
		changed(c, "monitoring changed")
		return nil, nil
	})
	handle("POST /api/connections/{id}/items/{item}/search", func(_ http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error) {
		a, ok := app.(apps.Searcher)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		if err := a.SearchNow(r.Context(), r.PathValue("item")); err != nil {
			return nil, err
		}
		changed(c, "search started")
		return nil, nil
	})
	handle("GET /api/connections/{id}/items/{item}", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Detailer)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.Details(r.Context(), r.PathValue("item"))
	})
	episodes := func(pattern, what string, act func(ctx context.Context, a apps.Episodes, v episodeRequest) error) {
		handle(pattern, func(w http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error) {
			a, ok := app.(apps.Episodes)
			if !ok {
				return nil, apps.ErrUnsupported
			}
			var v episodeRequest
			if err := web.Decode(w, r, &v); err != nil {
				return nil, err
			}
			if err := act(r.Context(), a, v); err != nil {
				return nil, err
			}
			changed(c, what)
			return nil, nil
		})
	}
	episodes("POST /api/connections/{id}/episodes/monitored", "episode monitoring changed", func(ctx context.Context, a apps.Episodes, v episodeRequest) error {
		if v.Monitored == nil {
			return web.BadRequest("Say whether to monitor")
		}
		return a.SetEpisodesMonitored(ctx, v.Episodes, *v.Monitored)
	})
	episodes("POST /api/connections/{id}/episodes/search", "episode search started", func(ctx context.Context, a apps.Episodes, v episodeRequest) error {
		if v.Season != nil {
			return a.SearchSeason(ctx, v.Series, *v.Season)
		}
		return a.SearchEpisodes(ctx, v.Episodes)
	})
	handle("GET /api/connections/{id}/queue", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Queue)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.Jobs(r.Context())
	})
	handle("POST /api/connections/{id}/queue", func(w http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error) {
		a, ok := app.(apps.Downloader)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		var v struct {
			URL      string `json:"url"`
			Name     string `json:"name"`
			Category string `json:"category"`
		}
		if err := web.Decode(w, r, &v); err != nil {
			return nil, err
		}
		if !downloadLink(v.URL) {
			return nil, web.BadRequest("Enter an http, https or magnet link")
		}
		if v.Category == "" {
			v.Category = c.Category
		}
		job, err := a.AddURL(r.Context(), v.URL, v.Name, v.Category)
		if err != nil {
			return nil, err
		}
		changed(c, "download added")
		return map[string]string{"id": job}, nil
	})
	control := func(pattern, what string, act func(apps.Control) func(context.Context, string) error) {
		handle(pattern, func(_ http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error) {
			a, ok := app.(apps.Control)
			if !ok {
				return nil, apps.ErrUnsupported
			}
			if err := act(a)(r.Context(), r.PathValue("job")); err != nil {
				return nil, err
			}
			changed(c, what)
			return nil, nil
		})
	}
	control("POST /api/connections/{id}/queue/{job}/pause", "download paused", func(a apps.Control) func(context.Context, string) error { return a.Pause })
	control("POST /api/connections/{id}/queue/{job}/resume", "download resumed", func(a apps.Control) func(context.Context, string) error { return a.Resume })
	control("DELETE /api/connections/{id}/queue/{job}", "download removed", func(a apps.Control) func(context.Context, string) error { return a.Remove })
	handle("GET /api/connections/{id}/calendar", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Calendar)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		from, to, err := window(r, time.Now())
		if err != nil {
			return nil, err
		}
		return a.Calendar(r.Context(), from, to)
	})
	handle("GET /api/connections/{id}/news-servers", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.NewsServers)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.NewsServers(r.Context())
	})
	handle("GET /api/connections/{id}/stats", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Stats)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.Stats(r.Context())
	})
	handle("GET /api/connections/{id}/sessions", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Sessions)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.Sessions(r.Context())
	})
	handle("GET /api/connections/{id}/actions", func(_ http.ResponseWriter, r *http.Request, app apps.App, _ Connection) (any, error) {
		a, ok := app.(apps.Actions)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		return a.Actions(r.Context())
	})
	handle("POST /api/connections/{id}/actions/{action}", func(_ http.ResponseWriter, r *http.Request, app apps.App, c Connection) (any, error) {
		a, ok := app.(apps.Actions)
		if !ok {
			return nil, apps.ErrUnsupported
		}
		if err := a.Run(r.Context(), r.PathValue("action")); err != nil {
			return nil, err
		}
		changed(c, "action "+r.PathValue("action")+" run")
		return nil, nil
	})
}

// classify turns a connector error into the right status. Connector messages
// never contain addresses or credentials.
func classify(err error) error {
	var known *web.Error
	switch {
	case err == nil || errors.As(err, &known):
		return err
	case errors.Is(err, apps.ErrUnsupported):
		return web.NotFound(err.Error())
	case errors.Is(err, apps.ErrInvalid):
		return web.BadRequest(err.Error())
	}
	return web.Upstream(err)
}

// window reads ?start and ?end as dates, defaulting to the coming fortnight.
func window(r *http.Request, now time.Time) (from, to time.Time, err error) {
	from, to = now.AddDate(0, 0, -1), now.AddDate(0, 0, 14)
	for name, target := range map[string]*time.Time{"start": &from, "end": &to} {
		if raw := r.URL.Query().Get(name); raw != "" {
			if *target, err = time.Parse(time.DateOnly, raw); err != nil {
				return from, to, web.BadRequest("Use dates like 2006-01-02")
			}
		}
	}
	if to.Before(from) || to.Sub(from) > 100*24*time.Hour {
		return from, to, web.BadRequest("Choose a range of up to 100 days")
	}
	return from, to, nil
}

type appInfo struct {
	apps.Kind
	Capabilities []string `json:"capabilities"`
	Enabled      bool     `json:"enabled"`
}

func (s *Store) listApps(http.ResponseWriter, *http.Request) (any, error) {
	out := []appInfo{}
	for _, k := range s.catalog.All() {
		app, err := k.New(apps.Settings{URL: "http://localhost"})
		if err != nil {
			return nil, err
		}
		out = append(out, appInfo{k, apps.Capabilities(app), s.enabled(k.Module)})
	}
	return out, nil
}

type status struct {
	ID      int64       `json:"id"`
	App     string      `json:"app"`
	Name    string      `json:"name"`
	Module  string      `json:"module"`
	OK      bool        `json:"ok"`
	Version string      `json:"version,omitempty"`
	Error   string      `json:"error,omitempty"`
	Stats   []apps.Stat `json:"stats"`
}

// dashboard checks every switched-on connection at once.
func (s *Store) dashboard(_ http.ResponseWriter, r *http.Request) (any, error) {
	list, err := s.List()
	if err != nil {
		return nil, err
	}
	out := []*status{}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, c := range list {
		kind, ok := s.catalog.Get(c.App)
		if !ok || !s.enabled(kind.Module) {
			continue
		}
		st := &status{ID: c.ID, App: c.App, Name: c.Name, Module: kind.Module, Stats: []apps.Stat{}}
		out = append(out, st)
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			defer cancel()
			app, err := s.Build(c)
			if err != nil {
				st.Error = err.Error()
				return
			}
			info, err := app.Test(ctx)
			if err != nil {
				st.Error = err.Error()
				return
			}
			st.OK, st.Version = true, info.Version
			if a, ok := app.(apps.Stats); ok {
				if stats, err := a.Stats(ctx); err == nil {
					st.Stats = stats
				}
			}
		}()
	}
	wg.Wait()
	return out, nil
}

// downloadLink accepts only what a download client fetches from elsewhere, so
// it cannot be pointed at a file on its own disk.
func downloadLink(link string) bool {
	u, err := url.Parse(link)
	if err != nil || len(link) > 8192 {
		return false
	}
	return u.Scheme == "magnet" || ((u.Scheme == "http" || u.Scheme == "https") && u.Host != "")
}

// episodeRequest names episodes, or one season of a series.
type episodeRequest struct {
	Episodes  []string `json:"episodes"`
	Series    string   `json:"series"`
	Season    *int     `json:"season"`
	Monitored *bool    `json:"monitored"`
}
