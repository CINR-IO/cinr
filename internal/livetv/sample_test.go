package livetv

import (
	"os"
	"testing"

	"github.com/CINR-IO/cinr/internal/channels"
)

// The sample list is what docs/COOLIFY.md asks testers to add.
func TestSamplePlaylistGroupsQualities(t *testing.T) {
	file, err := os.Open("../../docs/samples/test-playlist.m3u")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	entries, _, _, err := parseM3U(file)
	if err != nil {
		t.Fatal(err)
	}
	var streams []channels.Stream
	for _, e := range entries {
		streams = append(streams, channels.Stream{ID: e.ID, Name: e.Name, Category: e.Category})
	}
	if got := len(channels.Group(streams)); len(streams) != 9 || got != 5 {
		t.Fatalf("%d streams became %d channels, want 9 and 5", len(streams), got)
	}
}
