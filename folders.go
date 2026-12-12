package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/CINR-IO/cinr/internal/web"
)

// mediaFolder returns path when it is a real folder at or under root.
func mediaFolder(root, path string) (string, error) {
	base, e := filepath.EvalSymlinks(root)
	if e != nil {
		return "", e
	}
	if path == "" {
		return base, nil
	}
	clean := filepath.Clean(path)
	real, e := filepath.EvalSymlinks(clean)
	if e != nil || real != clean || (clean != base && !within(base, clean)) {
		return "", web.BadRequest("Choose a folder inside " + base)
	}
	if info, e := os.Stat(clean); e != nil || !info.IsDir() {
		return "", web.BadRequest("That is not a folder")
	}
	return clean, nil
}

// registerFolders lets setup pick and create library folders, so nobody has to
// type a path on a phone. It never looks outside the media folder.
func registerFolders(m *http.ServeMux, root string, audit func(string)) {
	type listing struct {
		Root    string   `json:"root"`
		Path    string   `json:"path"`
		Parent  string   `json:"parent"`
		Folders []string `json:"folders"`
	}
	list := func(path string) (listing, error) {
		base, e := mediaFolder(root, "")
		if e != nil {
			return listing{}, e
		}
		dir, e := mediaFolder(root, path)
		if e != nil {
			return listing{}, e
		}
		out := listing{Root: base, Path: dir, Folders: []string{}}
		if dir != base {
			out.Parent = filepath.Dir(dir)
		}
		entries, e := os.ReadDir(dir)
		if e != nil {
			return out, web.BadRequest("CINR cannot read that folder")
		}
		for _, entry := range entries {
			if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && len(out.Folders) < 500 {
				out.Folders = append(out.Folders, entry.Name())
			}
		}
		return out, nil
	}
	m.HandleFunc("GET /api/folders", web.Handler(func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return list(r.URL.Query().Get("path"))
	}))
	m.HandleFunc("POST /api/folders", web.Handler(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var v struct {
			Path string `json:"path"`
			Name string `json:"name"`
		}
		if e := web.Decode(w, r, &v); e != nil {
			return nil, e
		}
		dir, e := mediaFolder(root, v.Path)
		if e != nil {
			return nil, e
		}
		name := strings.TrimSpace(v.Name)
		if name == "" || len(name) > 100 || strings.HasPrefix(name, ".") || name != safeName(name) {
			return nil, web.BadRequest("Enter a simple folder name")
		}
		made := filepath.Join(dir, name)
		if e = os.Mkdir(made, 0o755); e != nil && !os.IsExist(e) {
			return nil, web.Conflict("CINR cannot create a folder there. Check the media folder is writable")
		}
		audit("folder created: " + made)
		return list(made)
	}))
}
