package secrets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoundTripAndPurpose(t *testing.T) {
	box, err := New(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal("connection", "hunter2")
	if err != nil || !Sealed(sealed) || strings.Contains(sealed, "hunter2") {
		t.Fatalf("seal: %q %v", sealed, err)
	}
	if got, err := box.Open("connection", sealed); err != nil || got != "hunter2" {
		t.Fatalf("open: %q %v", got, err)
	}
	if _, err := box.Open("playlist", sealed); err == nil {
		t.Fatal("opened for the wrong purpose")
	}
	if got, _ := box.Open("connection", "plain"); got != "plain" {
		t.Fatal("legacy value changed")
	}
}

func TestLoadCreatesAndReusesKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	first, err := Load("", path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", info, err)
	}
	sealed, _ := first.Seal("p", "v")
	second, err := Load("", path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := second.Open("p", sealed); err != nil || got != "v" {
		t.Fatalf("reopen: %q %v", got, err)
	}
}
