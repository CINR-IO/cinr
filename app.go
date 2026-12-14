package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/CINR-IO/cinr/internal/auth"
	"github.com/CINR-IO/cinr/internal/livetv"
	"github.com/CINR-IO/cinr/internal/pairing"
	"github.com/CINR-IO/cinr/internal/relay"
	"github.com/CINR-IO/cinr/internal/secrets"
	"github.com/CINR-IO/cinr/internal/vpn"
	"github.com/CINR-IO/cinr/internal/web"
)

// The built web app. The repository holds a placeholder; the image build
// replaces it.
//
//go:embed web/*
var assets embed.FS

type serverConfig struct {
	password     string
	publicURL    string
	secureCookie bool
	// detectHTTPS applies when secureCookie was not set either way.
	detectHTTPS bool
	box         *secrets.Box
}

// newServer wires the packages together.
func newServer(db *sql.DB, cfg serverConfig) (http.Handler, error) {
	audit := func(action string) {
		if _, e := db.Exec("INSERT INTO audit(action,created) VALUES(?,?)", action, time.Now().Unix()); e != nil {
			log.Print(e)
		}
	}
	accounts, e := auth.New(db, cfg.secureCookie, audit)
	if e != nil {
		return nil, e
	}
	if cfg.detectHTTPS {
		accounts.DetectHTTPS()
	}
	if e = accounts.EnsureAdmin(cfg.password); e != nil {
		return nil, e
	}
	if needed, e := accounts.NeedsAdmin(); e != nil {
		return nil, e
	} else if needed {
		log.Print("no account yet: open CINR in a browser to create the admin account")
	}
	playlists, e := livetv.New(db, cfg.box)
	if e != nil {
		return nil, e
	}
	if cfg.publicURL != "" {
		if u, err := url.Parse(cfg.publicURL); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, errors.New("CINR_PUBLIC_URL must be an http or https address")
		}
	}
	tvs, e := pairing.New(db, playlists, cfg.publicURL, audit)
	if e != nil {
		return nil, e
	}
	locations, e := vpn.New(db, cfg.box)
	if e != nil {
		return nil, e
	}
	locations.UsedBy = playlists.UsingVPN
	playlists.Tunnel = locations.Transport
	streams := relay.New(cfg.box)
	streams.Route = func(ctx context.Context, device, playlist int64) (http.RoundTripper, error) {
		gone := &web.Error{Status: http.StatusNotFound, Message: "This stream link no longer works"}
		owner, err := tvs.Owner(device)
		if err != nil {
			return nil, gone
		}
		p, err := playlists.Get(owner, playlist)
		if err != nil || p.VPN == 0 {
			return nil, gone
		}
		return playlists.Route(ctx, p.VPN)
	}
	tvs.Relay = streams.Link
	accounts.OnRemove(playlists.RemoveOwner)
	accounts.OnRemove(tvs.RemoveOwner)

	sub, e := fs.Sub(assets, "web")
	if e != nil {
		return nil, e
	}

	public := http.NewServeMux()
	public.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if e := db.PingContext(r.Context()); e != nil {
			http.Error(w, "Database unavailable", 503)
			return
		}
		w.Write([]byte("ok"))
	})
	accounts.Public(public)
	// The logo files, so the sign-in page and a phone's home screen can show
	// them. Exact names only; everything else still needs an account.
	for _, name := range brandFiles {
		public.Handle("GET /"+name, http.FileServer(http.FS(sub)))
	}
	tvs.Public(public)
	streams.Register(public)

	private := http.NewServeMux()
	private.Handle("/", http.FileServer(http.FS(sub)))
	// The address a TV shows. The web app reads the code from it.
	private.HandleFunc("GET /link", func(w http.ResponseWriter, r *http.Request) {
		page, e := fs.ReadFile(sub, "index.html")
		if e != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	accounts.Private(private)
	playlists.Register(private, audit)
	tvs.Private(private)
	locations.Register(private, audit)
	registerBackup(private, db, audit)
	registerActivity(private, db)
	public.Handle("/", accounts.Require(private))
	go refreshPlaylists(playlists)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		if tvApp(w, r) {
			return
		}
		public.ServeHTTP(w, r)
	}), nil
}

var brandFiles = []string{"favicon.ico", "favicon.svg", "icon.svg", "icon-192.png", "icon-512.png", "icon-maskable-512.png", "apple-touch-icon.png", "manifest.webmanifest"}

// tvApp lets the packaged TV app, whose pages come from a file on the set, read
// the routes made for it. Those routes use the TV's own token and never a
// cookie. It reports whether the request was a preflight and is now answered.
func tvApp(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if (origin != "null" && origin != "file://") || (r.URL.Path != "/healthz" && !strings.HasPrefix(r.URL.Path, "/api/tv/")) {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
	w.Header().Add("Vary", "Origin")
	if r.Method != http.MethodOptions {
		return false
	}
	w.WriteHeader(http.StatusNoContent)
	return true
}

// refreshPlaylists reloads stale playlists, first just after starting so that
// an upgrade which needs them reloaded does not wait an hour.
func refreshPlaylists(playlists *livetv.Service) {
	for wait := 10 * time.Second; ; wait = time.Hour {
		time.Sleep(wait)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Minute)
		if e := playlists.RefreshDue(ctx); e != nil {
			log.Print("playlist refresh failed: ", e)
		}
		cancel()
	}
}
