package livetv

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGuideIsMatchedByNameOrByHandAndChannelsAreNumbered(t *testing.T) {
	s, _ := service(t)
	at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format("20060102150405 +0000") }
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/list.m3u" {
			fmt.Fprintf(w, "#EXTM3U url-tvg=\"%[1]s/guide.xml\"\n#EXTINF:-1,UK: News HD\n%[1]s/1.ts\n#EXTINF:-1,Mystery\n%[1]s/2.ts\n#EXTINF:-1,News+\n%[1]s/3.ts\n", server.URL)
			return
		}
		fmt.Fprintf(w, `<tv><channel id="news.uk"><display-name>News</display-name></channel>
<channel id="other.uk"><display-name>Other Channel</display-name></channel>
<programme start="%s" stop="%s" channel="news.uk"><title>Now showing</title></programme>
<programme start="%s" stop="%s" channel="news.uk"><title>Up next</title></programme>
<programme start="%[1]s" stop="%[2]s" channel="other.uk"><title>Elsewhere</title></programme></tv>`, at(-time.Hour), at(time.Hour), at(time.Hour), at(2*time.Hour))
	}))
	defer server.Close()
	p, err := s.Create(ctx, "ann", Input{Name: "Home", Kind: M3U, URL: server.URL + "/list.m3u"}, true)
	if err != nil || p.Error != "" {
		t.Fatal(p.Error, err)
	}
	read := func() map[string]Channel {
		list, err := s.Channels("ann", p.ID, true, false)
		if err != nil {
			t.Fatal(err)
		}
		if has, err := s.WhatIsOn("ann", p.ID, list); err != nil || !has {
			t.Fatal(has, err)
		}
		out := map[string]Channel{}
		for _, c := range list {
			out[c.Name] = c
		}
		return out
	}
	got := read()
	var news, mystery Channel
	for name, c := range got {
		switch {
		case c.GuideID == "news.uk":
			news = c
		case name == "Mystery":
			mystery = c
		}
	}
	if news.Now == nil || news.Now.Title != "Now showing" || news.Next == nil || news.Next.Title != "Up next" {
		t.Fatalf("name not matched: %+v", got)
	}
	if !mystery.NoGuide || !got["News+"].NoGuide {
		t.Fatalf("matched too freely: %+v", got)
	}
	found, err := s.SearchGuide("ann", p.ID, "other")
	if err != nil || len(found) != 1 || found[0].ID != "other.uk" {
		t.Fatal(found, err)
	}
	if _, err := s.SearchGuide("bob", p.ID, "other"); err == nil {
		t.Fatal("another account searched the guide")
	}
	renamed := "The Bulletin"
	if err := s.EditChannel("ann", p.ID, news.Key, ChannelEdit{Name: &renamed}); err != nil {
		t.Fatal(err)
	}
	if after := read()[renamed]; after.GuideID != "news.uk" || after.NoGuide {
		t.Fatalf("renaming lost the guide: %+v", after)
	}
	pick := "Other.UK"
	if err := s.EditChannel("ann", p.ID, mystery.Key, ChannelEdit{Guide: &pick}); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if c := read()["Mystery"]; !c.GuideChosen || c.Now == nil || c.Now.Title != "Elsewhere" {
		t.Fatalf("hand-picked match lost: %+v", c)
	}
	from := 101
	if err := s.EditChannels("ann", p.ID, []string{mystery.Key, news.Key}, nil, &from); err != nil {
		t.Fatal(err)
	}
	list, _ := s.Channels("ann", p.ID, true, false)
	if list[0].Key != mystery.Key || list[0].Number != 101 || list[1].Number != 102 || list[2].Number != 0 {
		t.Fatalf("numbering: %+v", list)
	}
	hide := true
	if err := s.EditChannels("ann", p.ID, []string{mystery.Key, news.Key}, &hide, nil); err != nil {
		t.Fatal(err)
	}
	if visible, _ := s.Channels("ann", p.ID, false, false); len(visible) != 1 {
		t.Fatal(visible)
	}
	if err := s.EditChannels("bob", p.ID, []string{news.Key}, &hide, nil); err == nil {
		t.Fatal("another account edited channels")
	}
}
