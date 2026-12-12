package channels

import (
	"slices"
	"testing"
)

func list(category string, names ...string) []Stream {
	var out []Stream
	for _, n := range names {
		out = append(out, Stream{ID: n, Name: n, Category: category})
	}
	return out
}

func names(channels []Channel) []string {
	var out []string
	for _, c := range channels {
		out = append(out, c.Name)
	}
	return out
}

func TestGroupsVersionsBestFirst(t *testing.T) {
	got := Group(list("Sport",
		"Sky Sports Football SD", "Sky Sports Football FHD", "Sky Sports Football HD",
		"Sky Sports Golf FHD"))
	if want := []string{"Sky Sports Football", "Sky Sports Golf"}; !slices.Equal(names(got), want) {
		t.Fatalf("channels = %q, want %q", names(got), want)
	}
	var order []Quality
	for _, v := range got[0].Versions {
		order = append(order, v.Quality)
	}
	if !slices.Equal(order, []Quality{FHD, HD, SD}) {
		t.Fatalf("order = %v", order)
	}
}

func TestKeepsDifferentChannelsApart(t *testing.T) {
	streams := list("UK", "Channel 4 HD", "Channel 4 +1 HD", "Sky Sports 1 HD", "Sky Sports 2 HD", "HD Movies")
	streams = append(streams, list("USA", "Channel 4 SD")...)
	if got := Group(streams); len(got) != 6 {
		t.Fatalf("channels = %q", names(got))
	}
}

func TestTagSpellingAndSplitCategories(t *testing.T) {
	streams := list("Sports FHD", "Sky  Sports News [FHD]")
	streams = append(streams, list("Sports SD", "sky sports news | sd")...)
	got := Group(streams)
	if len(got) != 1 || len(got[0].Versions) != 2 || got[0].Category != "Sports" {
		t.Fatalf("got %+v", got)
	}
}

func TestSameQualityTwiceIsABackup(t *testing.T) {
	got := Group([]Stream{{ID: "a", Name: "Dave HD"}, {ID: "b", Name: "Dave HD"}})
	if len(got) != 1 || got[0].Versions[0].Stream.ID != "a" || got[0].Versions[1].Stream.ID != "b" {
		t.Fatalf("got %+v", got)
	}
}

func TestFlagsDoubtfulGroups(t *testing.T) {
	got := Group(list("UK", "Dave HD", "Dave"))
	if len(got) != 2 || got[0].Review != ReviewUntagged || got[1].Review != ReviewUntagged {
		t.Fatalf("untagged: %+v", got)
	}
	got = Group([]Stream{{Name: "Gold HD", GuideID: "gold.uk"}, {Name: "Gold SD", GuideID: "gold.ie"}})
	if len(got) != 1 || got[0].Review != ReviewGuideID {
		t.Fatalf("guide IDs: %+v", got)
	}
}

func TestPinsAndKeys(t *testing.T) {
	streams := []Stream{
		{ID: "1", Name: "News HD", Category: "UK"},
		{ID: "2", Name: "News SD", Category: "UK"},
		{ID: "3", Name: "Extra", Category: "UK"},
		{ID: "4", Name: "Extra", Category: "UK"},
	}
	first := Group(streams)
	if len(first) != 3 || first[1].Key == first[2].Key {
		t.Fatalf("%+v", first)
	}
	// A refresh with new stream IDs keeps the keys.
	for i := range streams {
		streams[i].ID += "0"
	}
	for i, c := range Group(streams) {
		if c.Key != first[i].Key {
			t.Fatal("key changed", c.Name)
		}
	}
	// Separate one pair and join another.
	streams[0].Pin, streams[1].Pin = "a", "b"
	streams[2].Pin, streams[3].Pin = "c", "c"
	pinned := Group(streams)
	if len(pinned) != 3 || len(pinned[2].Versions) != 2 || pinned[2].Review != "" {
		t.Fatalf("%+v", pinned)
	}
}
