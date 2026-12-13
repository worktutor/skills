package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func testDB(t *testing.T) local {
	t.Helper()
	s, err := openDB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return local{s}
}

func TestClaims(t *testing.T) {
	t.Setenv("WT_SESSION", "")
	t.Setenv("WT_HOME", filepath.Join(t.TempDir(), "test #1?"))
	s := testDB(t)
	item, err := add(s.DB, "owner", readyTask("Check inventory"))
	if err != nil {
		t.Fatal(err)
	}
	const count = 12
	var group sync.WaitGroup
	start := make(chan struct{})
	results := make(chan Task, count)
	for i := range count {
		client := testDB(t)
		group.Go(func() {
			<-start
			task, err := client.Change("claim-next", "", params{"agent": fmt.Sprint(i), "ttl": 300})
			if err == nil {
				results <- task
			} else if err.Error() != "no ready tasks" {
				t.Error(err)
			}
		})
	}
	close(start)
	group.Wait()
	if len(results) != 1 {
		t.Fatalf("got %d winners", len(results))
	}
	winner := <-results
	if winner.ID != item.ID || winner.Claim == "" {
		t.Fatal("missing claim")
	}
	shown, err := s.Show(item.ID)
	if err != nil || shown.Claim != "" || shown.Status != "active" {
		t.Fatal("invalid task after claim")
	}
	if _, err = s.Exec("UPDATE tasks SET expires=unixepoch()-1"); err != nil {
		t.Fatal(err)
	}
	old := params{"agent": "old", "claim": winner.Claim, "evidence": "obsolete"}
	if _, err = s.Change("submit", item.ID, old); err == nil {
		t.Fatal("accepted expired claim")
	}
	next, err := s.Change("claim-next", "", params{"agent": "new", "ttl": 300})
	if err != nil || next.Claim == winner.Claim {
		t.Fatal("failed to reclaim", err)
	}
	for _, op := range []string{"submit", "release", "renew"} {
		if _, err = s.Change(op, item.ID, old); err == nil {
			t.Fatal("accepted stale token", op)
		}
	}
	events, err := s.History("", 25)
	b, _ := json.Marshal(events)
	if err != nil || len(events) != 3 || strings.Contains(string(b), winner.Claim) {
		t.Fatal("unexpected history")
	}
}

func TestScale(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	s := testDB(t)
	_, err := s.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<10000)
 INSERT INTO tasks(id,title,priority,project,description,limits_text,check_text,created,updated)
 SELECT 't'||i,'Task '||i,i%5,'P'||(i%4),'','','',i,i FROM n`)
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.List(filter{Project: "P0", Status: "captured", Limit: 50})
	if err != nil || len(page) != 50 || page[0].ID != "t20" {
		t.Fatal("page/order", err)
	}
	found, err := s.List(filter{Search: "task 10000"})
	if err != nil || len(found) != 1 || found[0].ID != "t10000" {
		t.Fatal("search", err)
	}
	if _, err = s.Exec("PRAGMA user_version=999"); err != nil {
		t.Fatal(err)
	}
	if _, err = openDB(); err == nil {
		t.Fatal("silently opened newer DB")
	}
}

func TestRemoteFailsClosed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("WT_HOME", dir)
	t.Setenv("WT_MODE", "remote")
	t.Setenv("WT_TOKEN", "")
	t.Setenv("WT_URL", "https://worktutor.ai")
	if err := run([]string{"add", "Private"}); err == nil {
		t.Fatal("missing auth")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("unexpected local fallback")
	}
	for _, u := range []string{"http://worktutor.ai", "https://wrong.example/path", "https://a@b", ""} {
		if _, err := newRemote(u, "test"); err == nil {
			t.Fatal(u)
		}
	}
}
