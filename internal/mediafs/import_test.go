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
