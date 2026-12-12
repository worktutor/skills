package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func readOutput(t *testing.T, args ...string) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	defer func() { os.Stdout = saved }()
	os.Stdout = w
	data := make(chan []byte, 1)
	go func() { out, _ := io.ReadAll(r); r.Close(); data <- out }()
	err = run(args)
	w.Close()
	got := <-data
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func TestPrimeNoImplicitStore(t *testing.T) {
	home := isolated(t)
	t.Setenv("WT_MODE", "remote")
	if got := readOutput(t, "prime"); !strings.Contains(got, "No tasks read") {
		t.Fatal(got)
	}
	if err := run([]string{"prime", "--project", "events"}); err == nil {
		t.Fatal("remote without credentials")
	}
	t.Setenv("WT_MODE", "local")
	if got := readOutput(t, "prime", "--project", "events"); !strings.Contains(got, "No local backlog") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(home, ".worktutor")); !os.IsNotExist(err) {
		t.Fatal("created store")
	}
	mustRun(t, "project", "create", "events")
	mustRun(t, "project", "link", "events")
	if got := readOutput(t, "prime"); !strings.Contains(got, "events") {
		t.Fatal(got)
	}
	path := filepath.Join(home, ".worktutor", "tasks.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = raw.Exec(schema + hierarchy); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	before, _ := os.ReadFile(path)
	if err := run([]string{"prime"}); err == nil {
		t.Fatal("read old schema")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("prime changed old database")
	}
}

func TestScopedPrime(t *testing.T) {
	home := isolated(t)
	mustRun(t, "project", "create", "events")
	mustRun(t, "project", "link", "events")
	for _, title := range []string{"Compare rooms", "Draft agenda", "Choose dates"} {
		mustRun(t, "add", title)
	}
	other := strings.TrimSpace(readOutput(t, "add", "PRIVATE", "--project", "other", "--silent"))
	store := testDB(t)
	tasks, err := store.List(filter{Project: registry(t).find("events").ID})
	if err != nil || len(tasks) != 3 {
		t.Fatal(err)
	}
	id := tasks[0].ID
	mustRun(t, "note", id, "Check source\nwith Lee")
	path := filepath.Join(home, ".worktutor", "tasks.db")
	before, _ := os.ReadFile(path)
	var result briefing
	got := readOutput(t, "prime", "--json", "--limit", "1")
	if err = json.Unmarshal([]byte(got), &result); err != nil || result.Counts["captured"] != 3 || len(result.Items) != 1 || result.Items[0].ID != id || strings.Contains(got, "PRIVATE") {
		t.Fatal("scope or counts", got, err)
	}
	if err := run([]string{"prime", other}); err == nil {
		t.Fatal("read wrong project")
	}
	got = readOutput(t, "prime", id)
	if !strings.Contains(got, "Check source with Lee") || strings.Contains(got, "Draft agenda") || strings.Contains(got, "description") {
		t.Fatal(got)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("prime changed data")
	}
}

func TestPrimeRemoteReadOnly(t *testing.T) {
	isolated(t)
	t.Setenv("WT_MODE", "remote")
	t.Setenv("WT_TOKEN", "sensitive")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/tasks" || r.URL.Query().Get("project") != "events" {
			t.Error("wrong scope or method")
		}
		io.WriteString(w, `[{"id":"wt-1111111111","project":"events","title":"Venue","status":"active","claim":"secret","description":"private terms","assignee":"Sam","expires":2000000000}]`)
	}))
	defer server.Close()
	t.Setenv("WT_URL", server.URL)
	got := readOutput(t, "prime", "--project", "events", "--json")
	if strings.Contains(got, "secret") || strings.Contains(got, "sensitive") || strings.Contains(got, "private terms") || !strings.Contains(got, "Sam") {
		t.Fatal("brief disclosure or missing assignment")
	}
}

func TestPrimeRejectsUnscopedResponse(t *testing.T) {
	isolated(t)
	t.Setenv("WT_MODE", "remote")
	t.Setenv("WT_TOKEN", "test")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[{"id":"wt-1111111111","project":"other","status":"active","title":"Private work"}]`)
	}))
	defer server.Close()
	t.Setenv("WT_URL", server.URL)
	err := run([]string{"prime", "--project", "events"})
	if err == nil || !strings.Contains(err.Error(), "outside the requested project") {
		t.Fatal("unexpected result", err)
	}
}

func TestOnboard(t *testing.T) {
	isolated(t)
	t.Setenv("WT_MODE", "unavailable")
	if readOutput(t, "onboard") != onboarding {
		t.Fatal("wrong snippet")
	}
	if _, e := os.Stat("AGENTS.md"); !os.IsNotExist(e) {
		t.Fatal("preview wrote")
	}
	if e := os.WriteFile("AGENTS.md", []byte("Existing guidance"), 0600); e != nil {
		t.Fatal(e)
	}
	mustRun(t, "onboard", "--write")
	mustRun(t, "onboard", "--write")
	got, _ := os.ReadFile("AGENTS.md")
	if string(got) != "Existing guidance\n\n"+onboarding {
		t.Fatal("existing guidance changed or duplicated")
	}
	if e := os.Rename("AGENTS.md", "target"); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink("target", "AGENTS.md"); e != nil {
		t.Fatal(e)
	}
	if err := run([]string{"onboard", "--write"}); err == nil {
		t.Fatal("followed a link")
	}
}

func TestInstallWork(t *testing.T) {
	isolated(t)
	old := workFiles
	defer func() { workFiles = old }()
	workFiles = fstest.MapFS{"SKILL.md": {Data: []byte("test")}, "references/check.md": {Data: []byte("check")}}
	args := []string{"install", "--dir", "my-skills"}
	if err := run(append(args, "--check")); err == nil {
		t.Fatal("premature match")
	}
	mustRun(t, args...)
	mustRun(t, args...)
	mustRun(t, append(args, "--check")...)
	if err := os.WriteFile("my-skills/work/SKILL.md", []byte("mine"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(args); err == nil {
		t.Fatal("replaced existing files")
	}
	got, _ := os.ReadFile("my-skills/work/SKILL.md")
	if string(got) != "mine" {
		t.Fatal("overwritten")
	}
}

func TestPlanning(t *testing.T) {
	isolated(t)
	s := testDB(t)
	first, err := add(s.DB, "Lee", readyTask("Compare"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]string{{"defer", first.ID, "2001-01-01"}, {"update", first.ID, "--due", "2027-02-29"}, {"add", "x", "--label", "!"}, {"update", first.ID, "--label", "one", "--clear-labels"}} {
		if run(bad) == nil {
			t.Fatal("invalid options accepted", bad)
		}
	}
	mustRun(t, "update", first.ID, "--label", "event", "--label", "room", "--label", "event", "--due", "2001-01-01")
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	mustRun(t, "defer", first.ID, tomorrow)
	if _, err = s.Change("claim", first.ID, params{"agent": "Sam", "ttl": 60}); err == nil {
		t.Fatal("claimed deferred")
	}
	if got := readOutput(t, "ready", "--label", "event", "--json"); strings.TrimSpace(got) != "[]" {
		t.Fatal(got)
	}
	if got := readOutput(t, "list", "--label", "room", "--overdue"); !strings.Contains(got, "deferred") {
		t.Fatal(got)
	}
	if _, err = s.Exec("UPDATE tasks SET defer_until=date('now')"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Show(first.ID)
	if err != nil || got.Status != "open" || len(got.Labels) != 2 {
		t.Fatal("deferral expiry", err)
	}
	mustRun(t, "update", first.ID, "--clear-labels", "--due", "none")
	got, err = s.Show(first.ID)
	if err != nil || len(got.Labels) != 0 || got.Due != "" {
		t.Fatal("failed clear", err)
	}
}
