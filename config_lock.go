package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// A shared volume lock excludes both another server and an online restore.
func lockConfigAt(dir string) (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(dir, "cinr.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, fmt.Errorf("configuration is in use; stop CINR before restoring: %w", e)
	}
	return f, nil
}
