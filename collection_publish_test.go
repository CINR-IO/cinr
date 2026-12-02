package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCollectionCatalogueIndependentAndOwnership(t *testing.T) {
	db := acquisitionDB(t)
	db.Exec("INSERT INTO titles VALUES(1,'movie',42,'Independent Movie','','','2025','/data',1,1)")
	items, e := catalogueCollectionItems(db)
	if e != nil || len(items) != 1 || items[0].ProviderIDs["Tmdb"] != "42" {
		t.Fatal(items, e)
	}
	db.Exec("CREATE TABLE collections(id INTEGER PRIMARY KEY,name TEXT,region TEXT,provider INTEGER,members TEXT,updated INTEGER,emby_id TEXT)")
	db.Exec("INSERT INTO collections VALUES(1,'Service','GB',8,?,unixepoch(),'owned')", encode([]CollectionMember{{ID: "1", Name: "Independent Movie", Kind: "movie", TMDB: "42"}}))
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("preview modified Emby")
		}
		if r.URL.Path == "/Items/owned" {
			jsonResponse(w, map[string]any{"Id": "owned", "Name": "Personal collection", "Type": "BoxSet"})
			return
		}
		jsonResponse(w, map[string]any{"Items": []map[string]any{{"Id": "emby42", "Name": "Independent Movie", "Type": "Movie", "ProviderIds": map[string]string{"Tmdb": "42"}}}, "TotalRecordCount": 1})
	}))
	defer s.Close()
	t.Setenv("EMBY_URL", s.URL)
	t.Setenv("EMBY_API_KEY", "test")
	if _, e = planCollection(context.Background(), db, 1); e == nil {
		t.Fatal("foreign collection ownership accepted")
	}
	db.Exec("UPDATE collections SET emby_id='' WHERE id=1")
	plan, e := planCollection(context.Background(), db, 1)
	if e != nil || len(plan.Add) != 1 || plan.Add[0].ID != "emby42" {
		t.Fatal(plan, e)
	}
}
