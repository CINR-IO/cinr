package main

import "testing"

func TestProviderQuery(t *testing.T) {
	p, v, ok := providerQuery("tv", "GB", "8", "2")
	if !ok || p != "/discover/tv" || v.Get("watch_region") != "GB" || v.Get("with_watch_providers") != "8" || v.Get("with_watch_monetization_types") != "flatrate" {
		t.Fatal(p, v, ok)
	}
	for _, x := range []string{"../", "0", "8|9"} {
		if _, _, ok := providerQuery("tv", "GB", x, "1"); ok {
			t.Fatal("invalid provider accepted")
		}
	}
	if _, _, ok := providerQuery("movie", "gb", "", ""); ok {
		t.Fatal("invalid region accepted")
	}
}
