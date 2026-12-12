package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func terms() map[string]string {
	fields := orderTemplate()
	for k := range fields {
		fields[k] = "Test " + k
	}
	return fields
}

func readyTask(title string) Task {
	p, err := orderFields(terms())
	if err != nil {
		panic(err)
	}
	return Task{Title: title, Description: p["description"].(string), Check: p["check"].(string), Limits: p["limits"].(string)}
}

func TestPrepare(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WT_HOME", dir)
	t.Setenv("WT_MODE", "local")
	s := testDB(t)
	task, err := add(s.DB, "owner", Task{Title: "Inventory", Project: "Warehouse", Description: "Earlier notes"})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "order.json")
	write := func(raw string) error {
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		return run([]string{"prepare", task.ID, "--file", file})
	}
	raw, _ := json.Marshal(terms())
	for _, bad := range []string{"{}", string(raw) + "{}", `{"target":"bad",` + string(raw[1:]), `{"typo":"x",` + string(raw[1:]), strings.Replace(string(raw), "Test authority", " ", 1), strings.Replace(string(raw), "Test limits", `A\nB`, 1)} {
		if write(bad) == nil {
			t.Fatal("accepted malformed terms")
		}
	}
	if got, e := s.Show(task.ID); e != nil || got.Description != "Earlier notes" {
		t.Fatal("changed capture", e)
	}
	if err := write(string(raw)); err != nil {
		t.Fatal(err)
	}
	got, e := s.Show(task.ID)
	if e != nil || got.Title != task.Title || got.Project != task.Project || !prepared(got.Description, got.Limits, got.Check) || got.Check != "Test quality" {
		t.Fatal("order lost fields", e)
	}
}

func TestReadiness(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	s := testDB(t)
	put := func(task Task) Task {
		got, err := add(s.DB, "owner", task)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	legacy := put(Task{Title: "Legacy", Description: "Free text", Limits: "Local only", Check: "Read it"})
	bad := readyTask("Missing purpose")
	bad.Description = strings.Replace(bad.Description, "Test purpose", "   ", 1)
	capture := put(bad)
	a := params{"agent": "worker", "ttl": 300}
	for _, item := range []Task{legacy, capture, put(Task{Title: "Title"})} {
		if item.Status != "captured" {
			t.Fatal(item.Status)
		}
		if _, err := s.Change("claim", item.ID, a); err == nil {
			t.Fatal("claimed a capture")
		}
	}
	if _, err := s.Change("claim-next", "", a); err == nil {
		t.Fatal("selected a capture")
	}
	ready := put(readyTask("Prepared"))
	if _, err := s.Change("close", ready.ID, a); err == nil {
		t.Fatal("closed a prepared order without review")
	}
	dep := params{"agent": "owner", "prerequisite": legacy.ID}
	if got, err := s.Change("depend", ready.ID, dep); err != nil || got.Status != "blocked" {
		t.Fatal("not blocked", err)
	}
	if _, err := s.Change("claim-next", "", a); err == nil {
		t.Fatal("selected blocked work")
	}
	if _, err := s.Change("close", legacy.ID, a); err == nil {
		t.Fatal("a dismissal released dependent work")
	}
	if _, err := s.Change("undepend", ready.ID, dep); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Change("close", legacy.ID, a); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(filter{Status: "open", Limit: 1})
	if err != nil || len(list) != 1 || list[0].ID != ready.ID {
		t.Fatal("bad ready list", err)
	}
	claimed, err := s.Change("claim-next", "", a)
	if err != nil || claimed.ID != ready.ID {
		t.Fatal("bad selection", err)
	}
	a["claim"] = claimed.Claim
	a["evidence"] = "First return"
	if _, err := s.Change("submit", ready.ID, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Change("reopen", ready.ID, a); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Change("update", ready.ID, params{"agent": "owner", "limits": " "}); err != nil || got.Status != "captured" {
		t.Fatal("bad downgrade", err)
	}
	ev, err := s.History(ready.ID, 10)
	if err != nil || len(ev) < 4 || ev[2].Note != "First return" || !strings.Contains(ev[3].Note, orderHeader) {
		t.Fatal("missing attempt history", err)
	}
}
