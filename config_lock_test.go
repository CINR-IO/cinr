package main

import "testing"

func TestConfigLockExcludesConcurrentRestore(t *testing.T) {
	dir := t.TempDir()
	lock, e := lockConfigAt(dir)
	if e != nil {
		t.Fatal(e)
	}
	if second, e := lockConfigAt(dir); e == nil {
		second.Close()
		t.Fatal("concurrent process lock allowed")
	}
	lock.Close()
	next, e := lockConfigAt(dir)
	if e != nil {
		t.Fatal(e)
	}
	next.Close()
}
