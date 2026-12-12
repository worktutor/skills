package main

import (
	"database/sql"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestV1BacklogMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WT_HOME", dir)
	raw, err := sql.Open("sqlite", filepath.Join(dir, "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = raw.Exec(schema + `
 INSERT INTO tasks(id,title,project,priority,description,limits_text,check_text,created,updated) VALUES
 ('first','Decide','events',0,'','','',1,1),('second','Publish','events',1,'','','',2,2);
 INSERT INTO deps VALUES ('second','first');
 INSERT INTO events(task,at,actor,action,note) VALUES ('first',1,'owner','add','original');`); err != nil {
		t.Fatal(err)
	}
	if err = raw.Close(); err != nil {
		t.Fatal(err)
	}
	s := testDB(t)
	for range 2 {
		if err = initDB(s.DB); err != nil {
			t.Fatal(err)
		}
		item, e := s.Show("first")
		if e != nil || item.Title != "Decide" || item.Parent != "" || len(item.Blocks) != 1 || item.Blocks[0] != "second" {
			t.Fatal(item, e)
		}
		events, e := s.History("first", 10)
		if e != nil || len(events) != 1 || events[0].Note != "original" {
			t.Fatal(events, e)
		}
	}
}

func TestKnowledgeWork(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	s := testDB(t)
	put := func(task Task, parent string) Task {
		t.Helper()
		task.Parent = parent
		got, err := add(s.DB, "Lee", task)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	change := func(op, id string, p params, pass bool) Task {
		t.Helper()
		p["agent"] = "Sam"
		got, err := s.Change(op, id, p)
		if pass != (err == nil) {
			t.Fatalf("%s %s success wanted %v, error %v", op, id, pass, err)
		}
		return got
	}
	plan := put(Task{Title: "Plan a meeting", Project: "Events"}, "")
	venue := put(Task{Title: "Venue"}, plan.ID)
	room := put(readyTask("Compare quotes"), venue.ID)
	agenda := put(readyTask("Write agenda"), plan.ID)
	invite := put(readyTask("Draft invitation"), plan.ID)
	put(readyTask("Another project"), "")
	if room.Project != "Events" {
		t.Fatal("no project inheritance")
	}
	if _, err := add(s.DB, "Lee", Task{Title: "Wrong", Project: "Other", Parent: plan.ID}); err == nil {
		t.Fatal("cross-project parent")
	}
	if _, err := add(s.DB, "Lee", Task{Title: "Wrong", Parent: "absent"}); err == nil {
		t.Fatal("missing parent")
	}
	for _, p := range []params{{"parent": room.ID}, {"parent": plan.ID}, {"project": "New"}} {
		change("update", plan.ID, p, false)
	}
	change("update", room.ID, params{"parent": ""}, true)
	change("update", room.ID, params{"parent": venue.ID}, true)
	link := func(id, pre string) { change("depend", id, params{"prerequisite": pre}, true) }
	link(invite.ID, room.ID)
	link(invite.ID, agenda.ID)
	change("depend", room.ID, params{"prerequisite": invite.ID}, false)
	direct, err := s.List(filter{Parent: plan.ID})
	if err != nil || len(direct) != 3 {
		t.Fatal("children", err)
	}
	ready, err := s.List(filter{Under: plan.ID, Status: "open"})
	if err != nil || len(ready) != 2 {
		t.Fatal("wrong scoped ready", err)
	}
	blocked, err := s.Show(invite.ID)
	if err != nil || len(blocked.BlockedBy) != 2 || blocked.Status != "blocked" {
		t.Fatal("blockers", err)
	}
	handler := backlog(s, "localhost")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/?status=tree&search=quotes", nil))
	if html := w.Body.String(); w.Code != 200 || !strings.Contains(html, "Plan a meeting") || !strings.Contains(html, "Compare quotes") || strings.Contains(html, "Write agenda") || strings.Contains(html, "ZgotmplZ") {
		t.Fatal("tree view lost context or filtering")
	}
	claim := change("claim-next", "", params{"under": venue.ID, "ttl": 60}, true)
	if claim.ID != room.ID {
		t.Fatal("claimed outside branch")
	}
	change("claim-next", "", params{"under": venue.ID, "ttl": 60}, false)
	noted := change("note", room.ID, params{"note": "Check access"}, true)
	if noted.LatestNote != "Sam: Check access" || noted.Status != "active" || noted.Description != room.Description || noted.Evidence != "" {
		t.Fatal("note changed terms")
	}
	change("submit", room.ID, params{"claim": claim.Claim, "evidence": "Room A fits"}, true)
	change("close", room.ID, params{"reason": "Verified"}, true)
	got, err := s.Show(invite.ID)
	if err != nil || len(got.BlockedBy) != 1 || got.BlockedBy[0] != agenda.ID {
		t.Fatal("lost other blocker", err)
	}
	change("close", venue.ID, params{}, true)
	closedParent := change("close", plan.ID, params{}, true)
	if closedParent.Status != "closed" {
		t.Fatal("parent")
	}
	rows, err := viewRows(s, filter{Status: "tree", Project: "Events", Limit: 51})
	if err != nil || len(rows) != 3 || rows[0].ID != plan.ID || rows[1].Depth != 1 || rows[1].Status == "closed" {
		t.Fatal("closed ancestor hid open work", err)
	}
	change("depend", agenda.ID, params{"prerequisite": plan.ID}, false)
}

func TestConcurrentMoves(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	s := testDB(t)
	a, err := add(s.DB, "Lee", Task{Title: "A"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := add(s.DB, "Lee", Task{Title: "B"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for id, parent := range map[string]string{a.ID: b.ID, b.ID: a.ID} {
		client := testDB(t)
		wg.Go(func() {
			_, err := client.Change("update", id, params{"agent": "Lee", "parent": parent})
			results <- err
		})
	}
	wg.Wait()
	if (<-results == nil) == (<-results == nil) {
		t.Fatal("expected exactly one valid move")
	}
}

func TestSharedPrerequisite(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	s := testDB(t)
	var ids []string
	for _, title := range []string{"Research", "Compare", "Cost", "Recommend"} {
		item, err := add(s.DB, "Lee", Task{Title: title})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	for _, edge := range [][2]int{{1, 0}, {2, 0}, {3, 1}, {3, 2}} {
		if _, err := s.Change("depend", ids[edge[0]], params{"agent": "Lee", "prerequisite": ids[edge[1]]}); err != nil {
			t.Fatal(err)
		}
	}
	root, err := s.Show(ids[3])
	if err != nil {
		t.Fatal(err)
	}
	rows, err := prerequisites(s, root)
	if err != nil || len(rows) != 5 || rows[4].ID != ids[0] || !rows[4].Reference {
		t.Fatal("missing shared prerequisite", err)
	}
}
