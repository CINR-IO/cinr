package mediafs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportSafety(t *testing.T) {
	for _, mode := range []string{"copy", "hardlink", "move"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "download.mkv")
			dst := filepath.Join(root, "library", "Movie.mkv")
			os.WriteFile(src, []byte("isolated test media"), 0600)
			if e := Import(root, root, src, dst, mode); e != nil {
				t.Fatal(e)
			}
			if b, e := os.ReadFile(dst); e != nil || string(b) != "isolated test media" {
				t.Fatal(e)
			}
			if mode == "move" {
				if _, e := os.Stat(src); !os.IsNotExist(e) {
					t.Fatal("source retained")
				}
			} else {
				if e := Import(root, root, src, dst, mode); e == nil {
					t.Fatal("overwrite permitted")
				}
				if _, e := os.Stat(src); e != nil {
					t.Fatal("source lost")
				}
			}
		})
	}
}
func TestRejectEscapesAndLinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	src := filepath.Join(root, "a.mkv")
	os.WriteFile(src, []byte("media"), 0600)
	os.Symlink(outside, filepath.Join(root, "link"))
	for _, dst := range []string{filepath.Join(outside, "a.mkv"), filepath.Join(root, "link", "a.mkv")} {
		if e := Import(root, root, src, dst, "copy"); e == nil {
			t.Fatal("unsafe destination accepted")
		}
	}
	if _, e := os.Stat(src); e != nil {
		t.Fatal(e)
	}
}

func TestRemoveAndMoveStayInsideRoot(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	write := func(path string) string {
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte("x"), 0600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	keep := write(filepath.Join(outside, "keep.mkv"))
	if Remove(root, keep) == nil {
		t.Fatal("removed a file outside the root")
	}
	if e := os.Symlink(outside, filepath.Join(root, "link")); e != nil {
		t.Fatal(e)
	}
	if Remove(root, filepath.Join(root, "link", "keep.mkv")) == nil {
		t.Fatal("removed through a symlink")
	}
	a := write(filepath.Join(root, "Show", "Season 01", "a.mkv"))
	b := write(filepath.Join(root, "b.mkv"))
	if Move(root, a, b) == nil {
		t.Fatal("replaced an existing file")
	}
	moved := filepath.Join(root, "Show", "c.mkv")
	if e := Move(root, a, moved); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(root, "Show", "Season 01")); !os.IsNotExist(e) {
		t.Fatal("empty folder kept")
	}
	if e := Remove(root, moved); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(root); e != nil {
		t.Fatal("root removed")
	}
	if _, e := os.Stat(keep); e != nil {
		t.Fatal("outside file lost")
	}
}
