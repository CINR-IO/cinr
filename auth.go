package main

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

// authenticated keeps role checks at the boundary for every registered module.
func authenticated(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, e := r.Cookie("cinr_session")
		var role string
		if e != nil || db.QueryRow("SELECT a.role FROM account_sessions s JOIN accounts a ON a.name=s.name WHERE s.token=? AND s.expires>?", digest(cookie.Value), time.Now().Unix()).Scan(&role) != nil {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.Error(w, "Unauthorized", 401)
			} else {
				http.Redirect(w, r, "/login", 303)
			}
			return
		}
		mutating := r.Method != "GET" && r.Method != "HEAD"
		if mutating && r.Header.Get("X-CINR-Action") == "" {
			http.Error(w, "Invalid request", 403)
			return
		}
		adminRead := strings.HasPrefix(r.URL.Path, "/api/search-automation") || strings.HasPrefix(r.URL.Path, "/api/indexers") || strings.HasPrefix(r.URL.Path, "/api/download-clients") || strings.HasPrefix(r.URL.Path, "/api/migration") || r.URL.Path == "/api/users" || r.URL.Path == "/api/metadata" || r.URL.Path == "/api/audit" || strings.HasPrefix(r.URL.Path, "/api/backup")
		if role != "admin" && (adminRead || (mutating && r.URL.Path != "/api/logout")) {
			http.Error(w, "Forbidden", 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}
