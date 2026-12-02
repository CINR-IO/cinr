package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthenticationAndRoles(t *testing.T) {
	db := acquisitionDB(t)
	db.Exec("CREATE TABLE accounts(name TEXT PRIMARY KEY,role TEXT)")
	db.Exec("CREATE TABLE account_sessions(token TEXT,name TEXT,expires INTEGER)")
	db.Exec("INSERT INTO accounts VALUES('admin','admin'),('viewer','viewer')")
	db.Exec("INSERT INTO account_sessions VALUES(?,'admin',unixepoch()+3600),(?,'viewer',unixepoch()+3600),(?,'admin',0)", digest("admin-token"), digest("viewer-token"), digest("expired"))
	handler := authenticated(db, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		method, path, token, action string
		status                      int
	}{{"GET", "/api/media", "", "", 401}, {"GET", "/api/media", "expired", "", 401}, {"GET", "/api/media", "viewer-token", "", 204}, {"POST", "/api/media", "viewer-token", "edit", 403}, {"GET", "/api/download-clients", "viewer-token", "", 403}, {"POST", "/api/media", "admin-token", "", 403}, {"POST", "/api/media", "admin-token", "edit", 204}, {"POST", "/api/logout", "viewer-token", "logout", 204}} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.token != "" {
			r.AddCookie(&http.Cookie{Name: "cinr_session", Value: tc.token})
		}
		r.Header.Set("X-CINR-Action", tc.action)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%+v: got %d", tc, w.Code)
		}
	}
}
