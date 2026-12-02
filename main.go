package main

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

//go:embed web/*
var assets embed.FS

type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}
type Report struct {
	Files      int       `json:"files"`
	Bytes      int64     `json:"bytes"`
	Duplicates [][]File  `json:"duplicates"`
	Empty      []string  `json:"empty"`
	Errors     []string  `json:"errors"`
	Running    bool      `json:"running"`
	Finished   time.Time `json:"finished"`
	Catalogue  []File    `json:"catalogue"`
}

func scan(root string) Report {
	r := Report{Duplicates: [][]File{}, Empty: []string{}, Errors: []string{}, Catalogue: []File{}}
	sizes := map[int64][]File{}
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			r.Errors = append(r.Errors, e.Error())
			return nil
		}
		if d.IsDir() {
			entries, e := os.ReadDir(p)
			if e == nil && len(entries) == 0 && p != root {
				r.Empty = append(r.Empty, p)
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		i, e := d.Info()
		if e != nil {
			r.Errors = append(r.Errors, e.Error())
			return nil
		}
		r.Files++
		r.Catalogue = append(r.Catalogue, File{p, i.Size()})
		key := p
		if st, ok := i.Sys().(*syscall.Stat_t); ok {
			key = fmt.Sprintf("%d:%d", st.Dev, st.Ino)
		}
		if seen[key] {
			return nil
		}
		seen[key] = true
		r.Bytes += i.Size()
		if i.Size() > 0 {
			sizes[i.Size()] = append(sizes[i.Size()], File{p, i.Size()})
		}
		return nil
	})
	if err != nil {
		r.Errors = append(r.Errors, err.Error())
	}
	for _, g := range sizes {
		if len(g) < 2 {
			continue
		}
		hashes := map[string][]File{}
		for _, f := range g {
			in, e := os.Open(f.Path)
			if e != nil {
				r.Errors = append(r.Errors, e.Error())
				continue
			}
			before, e := in.Stat()
			if e != nil {
				in.Close()
				continue
			}
			h := sha256.New()
			n, e := io.Copy(h, in)
			after, se := in.Stat()
			in.Close()
			if e != nil || se != nil || n != f.Size || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
				r.Errors = append(r.Errors, "Skipped changed file: "+f.Path)
				continue
			}
			k := fmt.Sprintf("%x", h.Sum(nil))
			hashes[k] = append(hashes[k], f)
		}
		for _, g := range hashes {
			if len(g) > 1 {
				r.Duplicates = append(r.Duplicates, g)
			}
		}
	}
	r.Finished = time.Now()
	return r
}
func encode(v any) string { b, _ := json.Marshal(v); return string(b) }
