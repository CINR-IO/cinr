package manage

import (
	"context"
	"testing"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/apps/apptest"
)

var ctx = context.Background()

func TestTdarr(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/v2/status":    `{"status":"good","version":"2.3"}`,
		"GET /api/v2/get-nodes": `{"n1":{"workers":{"w1":{},"w2":{}}}}`,
		"POST /api/v2/cruddb":   `{"totalFileCount":9,"table1Count":2,"table4Count":1,"sizeDiff":1.5}`,
	})
	a, err := newTdarr(server.Settings())
	if err != nil {
		t.Fatal(err)
	}
	if info, err := a.Test(ctx); err != nil || info.Version != "2.3" || server.Last().Header.Get("X-Api-Key") != "key" {
		t.Fatal(info, err)
	}
	stats, err := a.(apps.Stats).Stats(ctx)
	if err != nil || stats[1].Value != 2 || stats[3].Value != 3 || stats[5].Value != 1.5e9 {
		t.Fatal(stats, err)
	}
}

func TestCleanuparr(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/status":                     `{"application":{"version":"2.0"}}`,
		"GET /api/jobs":                       `[{"name":"Queue Cleaner","jobType":"QueueCleaner"},{"name":"Seeker","jobType":"Seeker"}]`,
		"POST /api/jobs/QueueCleaner/trigger": `{}`,
	})
	a, err := newCleanuparr(server.Settings())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Test(ctx); err != nil {
		t.Fatal(err)
	}
	actions := a.(apps.Actions)
	list, err := actions.Actions(ctx)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if err := actions.Run(ctx, "QueueCleaner"); err != nil {
		t.Fatal(err)
	}
	if err := actions.Run(ctx, "../auth/logout"); err == nil {
		t.Fatal("ran an unknown job")
	}
}

func TestReclaimerrNeverOffersDeletion(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/v1/tasks": `{"items":[{"id":"scan_cleanup_candidates","name":"Scan","can_run":true},{"id":"delete_cleanup_candidates","name":"Delete","can_run":true}]}`,
	})
	a, err := newReclaimerr(server.Settings())
	if err != nil {
		t.Fatal(err)
	}
	actions := a.(apps.Actions)
	list, err := actions.Actions(ctx)
	if err != nil || len(list) != 1 || list[0].ID != "scan_cleanup_candidates" || server.Last().Header.Get("Authorization") != "Bearer key" {
		t.Fatal(list, err)
	}
	if err := actions.Run(ctx, "delete_cleanup_candidates"); err == nil {
		t.Fatal("ran a deletion")
	}
}
