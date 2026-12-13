package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// The logo files load before sign-in; the pages around them do not.
func TestBrandFilesArePublic(t *testing.T) {
	db, e := openDatabase(filepath.Join(t.TempDir(), "cinr.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	app, e := newServer(db, serverConfig{root: t.TempDir(), password: "a-long-admin-password", box: testBox(t)})
	if e != nil {
		t.Fatal(e)
	}
	status := func(path string) int {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w.Code
	}
	for _, name := range brandFiles {
		// The built web files are not in the repository, so 404 is fine here.
		if code := status("/" + name); code != http.StatusOK && code != http.StatusNotFound {
			t.Errorf("/%s asks for sign-in: %d", name, code)
		}
	}
	for _, path := range []string{"/", "/sw.js", "/favicon.svg/x", "/icon.svg.map"} {
		if code := status(path); code != http.StatusSeeOther {
			t.Errorf("%s: %d, want the sign-in redirect", path, code)
		}
	}
}
