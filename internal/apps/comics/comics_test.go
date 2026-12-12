package comics

import (
	"context"
	"strings"
	"testing"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/apps/apptest"
)

var ctx = context.Background()

func TestKapowarr(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/volumes":        `{"error":null,"result":[{"id":1,"comicvine_id":9,"title":"Saga","issue_count":10,"issues_downloaded":4,"monitored":true}]}`,
		"GET /api/activity/queue": `{"error":null,"result":[{"id":2,"title":"Saga 5","status":"importing","progress":40}]}`,
		"POST /api/volumes":       `{"error":null,"result":{}}`,
		"GET /api/system/about":   `{"error":"ApiKeyInvalid","result":{}}`,
	})
	a, err := newKapowarr(server.Settings())
	if err != nil {
		t.Fatal(err)
	}
	items, err := a.(apps.Library).Library(ctx)
	if err != nil || items[0].Have != 4 || items[0].Total != 10 || !strings.Contains(server.Last().Query, "api_key=key") {
		t.Fatal(items, err)
	}
	if jobs, err := a.(apps.Queue).Jobs(ctx); err != nil || jobs[0].State != apps.Processing || jobs[0].Progress != 0.4 {
		t.Fatal(jobs, err)
	}
	if err := a.(apps.Adder).Add(ctx, apps.AddRequest{ExternalID: "9", RootFolder: "1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Test(ctx); err == nil {
		t.Fatal("API error ignored")
	}
}

func TestMylar(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api": `{"success":true,"data":[{"id":"123","name":"Saga","year":"2012","totalIssues":60,"status":"Active"}]}`,
	})
	a, err := newMylar(server.Settings())
	if err != nil {
		t.Fatal(err)
	}
	items, err := a.(apps.Library).Library(ctx)
	if err != nil || items[0].Year != 2012 || !items[0].Monitored {
		t.Fatal(items, err)
	}
	if err := a.(apps.Monitor).SetMonitored(ctx, "1&cmd=shutdown", false); err == nil {
		t.Fatal("accepted a bad ID")
	}
}
