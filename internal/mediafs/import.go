// Package mediafs publishes imports without ever replacing an existing path.
package mediafs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func Within(root, path string) (string, error) {
	root, e := filepath.Abs(root)
	if e != nil {
		return "", e
	}
	path, e = filepath.Abs(path)
	if e != nil {
		return "", e
	}
	rel, e := filepath.Rel(root, path)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes configured root")
	}
	return path, nil
}

// resolve rejects symlinks in every existing component, including the mount root.
func resolve(path string) error {
	p := filepath.Clean(path)
	for {
		i, e := os.Lstat(p)
		if e == nil && i.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlinks are not allowed")
		}
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		parent := filepath.Dir(p)
		if parent == p {
			return nil
		}
		p = parent
	}
}
func Import(sourceRoot, destRoot, source, destination, mode string) error {
	if mode != "copy" && mode != "hardlink" && mode != "move" {
		return errors.New("invalid import mode")
	}
	src, e := Within(sourceRoot, source)
	if e != nil {
		return e
	}
	dst, e := Within(destRoot, destination)
	if e != nil {
		return e
	}
	if src == dst {
		return errors.New("source equals destination")
	}
	if e = resolve(src); e != nil {
		return e
	}
	if e = resolve(dst); e != nil {
		return e
	}
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	before, e := in.Stat()
	if e != nil || !before.Mode().IsRegular() || before.Size() == 0 {
		return errors.New("source must be a non-empty regular file")
	}
	if _, e = os.Lstat(dst); !os.IsNotExist(e) {
		return errors.New("destination exists or is inaccessible")
	}
	if e = os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
		return e
	}
	if mode == "hardlink" {
		return os.Link(src, dst)
	}
	tmp, e := os.CreateTemp(filepath.Dir(dst), ".cinr-import-*")
	if e != nil {
		return e
	}
	name := tmp.Name()
	defer os.Remove(name)
	n, e := io.Copy(tmp, in)
	if e == nil {
		e = tmp.Sync()
	}
	closeErr := tmp.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	after, e := in.Stat()
	if e != nil || n != before.Size() || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return errors.New("source changed while copying")
	}
	if e = os.Chmod(name, 0644); e != nil {
		return e
	}
	// Link atomically publishes a fully written temporary inode with no replacement.
	if e = os.Link(name, dst); e != nil {
		return fmt.Errorf("publish import: %w", e)
	}
	dir, e := os.Open(filepath.Dir(dst))
	if e != nil {
		return e
	}
	e = dir.Sync()
	dir.Close()
	if e != nil {
		return e
	}
	if mode == "move" {
		current, e := os.Lstat(src)
		if e != nil || !os.SameFile(before, current) || current.Size() != before.Size() || !current.ModTime().Equal(before.ModTime()) {
			return errors.New("published copy; source changed and was retained")
		}
		if e = os.Remove(src); e != nil {
			return fmt.Errorf("published copy; source retained: %w", e)
		}
	}
	return nil
}

// Remove deletes one regular file inside root, then any folders it leaves
// empty, stopping at root or a folder in keep. A file that is already gone is
// not an error.
func Remove(root, path string, keep ...string) error {
	p, e := Within(root, path)
	if e != nil {
		return e
	}
	if e = resolve(p); e != nil {
		return e
	}
	info, e := os.Lstat(p)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return errors.New("only regular files can be removed")
	}
	if e = os.Remove(p); e != nil {
		return e
	}
	base, e := filepath.Abs(root)
	if e != nil {
		return e
	}
	for dir := filepath.Dir(p); dir != base && strings.HasPrefix(dir, base+string(filepath.Separator)); dir = filepath.Dir(dir) {
		if slices.Contains(keep, dir) || os.Remove(dir) != nil {
			break // kept, or not empty
		}
	}
	return nil
}

// Move renames a file inside root without ever replacing another one.
func Move(root, from, to string, keep ...string) error {
	src, e := Within(root, from)
	if e != nil {
		return e
	}
	dst, e := Within(root, to)
	if e != nil {
		return e
	}
	if e = resolve(src); e != nil {
		return e
	}
	if e = resolve(dst); e != nil {
		return e
	}
	info, e := os.Lstat(src)
	if e != nil || !info.Mode().IsRegular() {
		return errors.New("source must be a regular file")
	}
	if _, e = os.Lstat(dst); !os.IsNotExist(e) {
		return errors.New("destination exists or is inaccessible")
	}
	if e = os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
		return e
	}
	// A hard link fails rather than replacing, which a rename would not.
	if e = os.Link(src, dst); e != nil {
		return fmt.Errorf("rename: %w", e)
	}
	return Remove(root, src, keep...)
}
