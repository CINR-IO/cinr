package downloads

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CINR-IO/cinr/internal/apps"
	"github.com/CINR-IO/cinr/internal/apps/apptest"
)

const hash = "0123456789abcdef0123456789abcdef01234567"

var ctx = context.Background()

func build(t *testing.T, id string, s apps.Settings) apps.App {
	t.Helper()
	for _, k := range Kinds() {
		if k.ID == id {
			a, err := k.New(s)
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
	}
	t.Fatal("unknown kind " + id)
	return nil
}

func TestSABnzbd(t *testing.T) {
	server := apptest.NewFunc(t, func(w http.ResponseWriter, _ *http.Request, body string) {
		switch {
		case strings.Contains(body, "mode=queue") && strings.Contains(body, "name=delete"):
			io.WriteString(w, `{"status":true,"nzo_ids":[]}`)
		case strings.Contains(body, "mode=queue"):
			io.WriteString(w, `{"queue":{"version":"4.5","kbpersec":"1024","mbleft":"5","diskspace1":"2","slots":[{"nzo_id":"SABnzbd_nzo_a","filename":"A","status":"Downloading","cat":"tv","percentage":"50","mb":"10"}]}}`)
		case strings.Contains(body, "mode=history") && strings.Contains(body, "name=delete"):
			io.WriteString(w, `{"status":true}`)
		case strings.Contains(body, "mode=history"):
			io.WriteString(w, `{"history":{"slots":[{"nzo_id":"SABnzbd_nzo_b","name":"B","status":"Completed","storage":"/done/B","category":"tv","bytes":100}]}}`)
		case strings.Contains(body, "mode=get_config"):
			io.WriteString(w, `{"config":{"servers":[{"name":"n","displayname":"News","host":"news.example","port":563,"ssl":1,"connections":20,"priority":0,"enable":true}]}}`)
		default:
			io.WriteString(w, `{"status":false,"error":"nope"}`)
		}
	})
	a := build(t, "sabnzbd", server.Settings())
	if info, err := a.Test(ctx); err != nil || info.Version != "4.5" {
		t.Fatal(info, err)
	}
	jobs, err := a.(apps.Queue).Jobs(ctx)
	if err != nil || len(jobs) != 2 || jobs[0].Progress != 0.5 || jobs[0].Speed != 1<<20 || jobs[1].State != apps.Completed || jobs[1].Path != "/done/B" {
		t.Fatalf("%+v %v", jobs, err)
	}
	servers, err := a.(apps.NewsServers).NewsServers(ctx)
	if err != nil || len(servers) != 1 || !servers[0].TLS || servers[0].Port != 563 || !servers[0].Enabled {
		t.Fatalf("%+v %v", servers, err)
	}
	control := a.(apps.Control)
	if err := control.Remove(ctx, "all"); err == nil {
		t.Fatal("removed everything")
	}
	if err := control.Remove(ctx, "SABnzbd_nzo_b"); err != nil || !strings.Contains(server.Last().Body, "mode=history") {
		t.Fatal(server.Last().Body, err)
	}
	if _, err := a.(apps.Downloader).AddURL(ctx, "http://example/x.nzb", "x", ""); err == nil {
		t.Fatal("rejected add reported success")
	}
}

func TestNZBGet(t *testing.T) {
	server := apptest.NewFunc(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if user, pass, _ := r.BasicAuth(); user != "user" || pass != "pass" {
			w.WriteHeader(401)
			return
		}
		switch {
		case strings.Contains(body, `"listgroups"`):
			io.WriteString(w, `{"result":[{"NZBID":1,"NZBName":"A","Status":"PAUSED","FileSizeMB":100,"RemainingSizeMB":25}]}`)
		case strings.Contains(body, `"history"`):
			io.WriteString(w, `{"result":[{"NZBID":2,"Name":"B","Status":"SUCCESS/ALL","DestDir":"/done/B"},{"NZBID":3,"Name":"C","Status":"FAILURE/PAR"}]}`)
		case strings.Contains(body, `"append"`):
			io.WriteString(w, `{"result":7}`)
		case strings.Contains(body, `"editqueue"`):
			io.WriteString(w, `{"result":true}`)
		case strings.Contains(body, `"config"`):
			io.WriteString(w, `{"result":[{"Name":"Server1.Host","Value":"news.example"},{"Name":"Server1.Port","Value":"563"},{"Name":"Server1.Encryption","Value":"yes"}]}`)
		default:
			io.WriteString(w, `{"error":{"code":1}}`)
		}
	})
	a := build(t, "nzbget", server.Settings())
	jobs, err := a.(apps.Queue).Jobs(ctx)
	if err != nil || len(jobs) != 3 || jobs[0].State != apps.Paused || jobs[0].Progress != 0.75 || jobs[1].State != apps.Completed || jobs[2].State != apps.Failed {
		t.Fatalf("%+v %v", jobs, err)
	}
	if id, err := a.(apps.Downloader).AddURL(ctx, "http://example/x", "Name", "tv"); err != nil || id != "7" {
		t.Fatal(id, err)
	}
	if body := server.Last().Body; !strings.Contains(body, `["Name.nzb","http://example/x","tv",0,false,false,"",0,"SCORE"]`) {
		t.Fatal(body)
	}
	if err := a.(apps.Control).Pause(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if servers, err := a.(apps.NewsServers).NewsServers(ctx); err != nil || len(servers) != 1 || !servers[0].TLS {
		t.Fatal(servers, err)
	}
}

func TestQBittorrentOldAndNewNames(t *testing.T) {
	server := apptest.NewFunc(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			w.WriteHeader(204) // 5.2 and later
		case "/api/v2/torrents/info":
			io.WriteString(w, `[{"hash":"`+hash+`","name":"A","state":"stoppedDL","progress":0.2},{"hash":"`+hash+`","name":"B","state":"stalledUP","progress":1}]`)
		case "/api/v2/torrents/add":
			io.WriteString(w, `{"success_count":1,"added_torrent_ids":["`+hash+`"]}`)
		case "/api/v2/torrents/pause": // 4.x
		default:
			http.NotFound(w, r)
		}
	})
	a := build(t, "qbittorrent", apps.Settings{URL: server.URL, Username: "u", Password: "p"})
	jobs, err := a.(apps.Queue).Jobs(ctx)
	if err != nil || jobs[0].State != apps.Paused || jobs[1].State != apps.Completed {
		t.Fatalf("%+v %v", jobs, err)
	}
	if id, err := a.(apps.Downloader).AddURL(ctx, "magnet:?x", "n", "c"); err != nil || id != hash {
		t.Fatal(id, err)
	}
	if err := a.(apps.Control).Pause(ctx, hash); err != nil || server.Last().Path != "/api/v2/torrents/pause" {
		t.Fatal(server.Last().Path, err)
	}
	if err := a.(apps.Control).Remove(ctx, "all"); err == nil {
		t.Fatal("removed everything")
	}
}

func TestTransmissionRetriesWithSession(t *testing.T) {
	server := apptest.NewFunc(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.Header.Get(sessionHeader) != "s1" {
			w.Header().Set(sessionHeader, "s1")
			w.WriteHeader(409)
			return
		}
		switch {
		case strings.Contains(body, "torrent-get"):
			io.WriteString(w, `{"result":"success","arguments":{"torrents":[{"hashString":"`+hash+`","name":"A","status":6,"percentDone":1,"downloadDir":"/d"}]}}`)
		case strings.Contains(body, "torrent-add"):
			io.WriteString(w, `{"result":"success","arguments":{"torrent-added":{"hashString":"`+hash+`"}}}`)
		default:
			io.WriteString(w, `{"result":"success","arguments":{}}`)
		}
	})
	a := build(t, "transmission", server.Settings())
	jobs, err := a.(apps.Queue).Jobs(ctx)
	if err != nil || jobs[0].State != apps.Completed || jobs[0].Path != "/d/A" {
		t.Fatalf("%+v %v", jobs, err)
	}
	if id, err := a.(apps.Downloader).AddURL(ctx, "magnet:?x", "", "tv"); err != nil || id != hash {
		t.Fatal(id, err)
	}
	if err := a.(apps.Control).Remove(ctx, hash); err != nil || !strings.Contains(server.Last().Body, `"delete-local-data":false`) {
		t.Fatal(server.Last().Body, err)
	}
}

func TestDeluge(t *testing.T) {
	server := apptest.NewFunc(t, func(w http.ResponseWriter, _ *http.Request, body string) {
		switch {
		case strings.Contains(body, "auth.login"), strings.Contains(body, "web.connected"):
			io.WriteString(w, `{"result":true}`)
		case strings.Contains(body, "web.update_ui"):
			io.WriteString(w, `{"result":{"torrents":{"`+hash+`":{"name":"A","state":"Seeding","progress":100,"save_path":"/d"}}}}`)
		case strings.Contains(body, "add_torrent_magnet"):
			io.WriteString(w, `{"result":"`+hash+`"}`)
		default:
			io.WriteString(w, `{"result":true}`)
		}
	})
	a := build(t, "deluge", server.Settings())
	jobs, err := a.(apps.Queue).Jobs(ctx)
	if err != nil || jobs[0].State != apps.Completed || jobs[0].Progress != 1 {
		t.Fatalf("%+v %v", jobs, err)
	}
	if id, err := a.(apps.Downloader).AddURL(ctx, "magnet:?x", "", ""); err != nil || id != hash {
		t.Fatal(id, err)
	}
	if err := a.(apps.Control).Remove(ctx, hash); err != nil || !strings.Contains(server.Last().Body, `false]`) {
		t.Fatal(server.Last().Body, err)
	}
}

func TestProwlarr(t *testing.T) {
	server := apptest.New(t, map[string]string{
		"GET /api/v1/indexer":      `[{"id":1,"name":"Idx","enable":true,"protocol":"usenet"}]`,
		"GET /api/v1/indexerstats": `{"indexers":[{"numberOfQueries":4,"numberOfGrabs":1}]}`,
	})
	a := build(t, "prowlarr", server.Settings())
	items, err := a.(apps.Library).Library(ctx)
	if err != nil || len(items) != 1 || !items[0].Monitored || server.Last().Header.Get("X-Api-Key") != "key" {
		t.Fatal(items, err)
	}
	if stats, err := a.(apps.Stats).Stats(ctx); err != nil || stats[1].Value != 4 {
		t.Fatal(stats, err)
	}
}

// SABnzbd refuses names it does not know, which looks like a wrong key unless
// it is said.
func TestSABnzbdRefusedName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Access denied - Hostname verification failed: https://sabnzbd.org/hostname-check", http.StatusForbidden)
	}))
	defer server.Close()
	_, err := build(t, "sabnzbd", apps.Settings{URL: server.URL, APIKey: "k"}).Test(ctx)
	if err == nil || !strings.Contains(err.Error(), "host_whitelist") {
		t.Fatalf("got %v", err)
	}
}
