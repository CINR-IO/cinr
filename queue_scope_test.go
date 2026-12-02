package main

import "testing"

func TestQueueScopeSeparatesEpisodesButPreventsDuplicateReleases(t *testing.T) {
	db := acquisitionDB(t)
	for _, entry := range []struct{ key, name string }{{"a", "Show.S01E01.1080p.WEB-DL"}, {"b", "Show.S01E02.1080p.WEB-DL"}} {
		if _, e := db.Exec("INSERT INTO download_queue(title_id,client,release_key,data,dispatch_name,state,created,scope_key) VALUES(1,1,?,'{}','dispatch','downloading',0,?)", entry.key, downloadScope(1, entry.name)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := db.Exec("INSERT INTO download_queue(title_id,client,release_key,data,dispatch_name,state,created,scope_key) VALUES(1,1,'c','{}','dispatch','downloading',0,?)", downloadScope(1, "Show.S01E01.1080p.Bluray")); e == nil {
		t.Fatal("duplicate episode allowed")
	}
}
