package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolated(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("WT_HOME", "")
	t.Setenv("WT_MODE", "local")
	t.Setenv("WT_PROJECT", "")
	t.Setenv("WT_PROJECTS_FILE", "")
	t.Setenv("WT_URL", "")
	t.Setenv("WT_TOKEN", "")
	t.Setenv("WT_CLAIM", "")
	t.Chdir(dir)
	return dir
}

func mustRun(t *testing.T, args ...string) {
	t.Helper()
	if err := run(args); err != nil {
		t.Fatalf("%q: %v", args, err)
	}
}

func registry(t *testing.T) catalog {
	t.Helper()
	file, err := projectFile()
	if err != nil {
		t.Fatal(err)
	}
	c, err := readCatalog(file)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func checkCurrent(t *testing.T, ref, want, source string) {
	t.Helper()
	ctx, err := registry(t).resolve(ref, "local")
	if err != nil {
		t.Fatal(err)
	}
	var got string
	if ctx.Project != nil {
		got = ctx.Project.Slug
	}
	if got != want || ctx.Resolution != source || ctx.Tracking != "explicit" {
		t.Fatalf("got %q via %q, want %q via %q", got, ctx.Resolution, want, source)
	}
}

func TestFolderDiscovery(t *testing.T) {
	home := isolated(t)
	t.Setenv("PATH", "")
	t.Setenv("WT_PROJECTS_FILE", filepath.Join(home, "dotfiles", "projects.toml"))
	checkCurrent(t, "", "", "none")
	for _, folder := range []string{"client/docs/notes", "client-two", "elsewhere"} {
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(home, "client"), "shortcut"); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "project", "create", "client")
	mustRun(t, "project", "create", "other")
	mustRun(t, "project", "link", "client", "shortcut")
	mustRun(t, "project", "link", "client", "elsewhere")
	mustRun(t, "project", "link", "other", "client/docs")
	if err := run([]string{"project", "link", "other", "client"}); err == nil {
		t.Fatal("overwrote binding")
	}
	t.Chdir("client-two")
	checkCurrent(t, "", "", "none")
	t.Chdir("../shortcut")
	checkCurrent(t, "", "client", "folder")
	t.Chdir("docs/notes")
	checkCurrent(t, "", "other", "parent")
	t.Setenv("WT_PROJECT", "client")
	checkCurrent(t, "", "client", "environment")
	checkCurrent(t, "other", "other", "flag")
	t.Setenv("WT_PROJECT", "missing")
	if _, err := registry(t).resolve("", "local"); err == nil {
		t.Fatal("ignored bad override")
	}
	t.Setenv("WT_PROJECT", "")
	mustRun(t, "project", "unlink", "..")
	checkCurrent(t, "", "client", "parent")
	if _, err := os.Stat(filepath.Join(home, ".worktutor")); !os.IsNotExist(err) {
		t.Fatal("unexpected database or configuration")
	}
	path, _ := projectFile()
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), home) || !strings.Contains(string(data), "~/client") {
		t.Fatalf("nonportable TOML: %s", data)
	}
}

func TestInvalidFilePreserved(t *testing.T) {
	home := isolated(t)
	path := filepath.Join(home, "projects.toml")
	t.Setenv("WT_PROJECTS_FILE", path)
	for _, data := range []string{"version = 2", "version = 1\nunknown = 3", "[malformed", "version=1\n[[project]]\nslug='bad'"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{"project", "create", "new"}); err == nil {
			t.Fatal("overwrote bad config")
		}
		got, _ := os.ReadFile(path)
		if string(got) != data {
			t.Fatal("original file changed")
		}
		if err := run([]string{"next", "--claim"}); err == nil {
			t.Fatal("ignored bad config")
		}
		mustRun(t, "goal", "Offline")
	}
}

func TestProjectIdentityAndScope(t *testing.T) {
	isolated(t)
	mustRun(t, "add", "Legacy", "--project", "Old label")
	mustRun(t, "project", "create", "client")
	mustRun(t, "project", "create", "other")
	mustRun(t, "project", "adopt", "client", "Old label")
	if err := run([]string{"next", "--claim"}); err == nil {
		t.Fatal("unbound global claim")
	}
	mustRun(t, "project", "link", "client")
	c := registry(t)
	id := c.find("client").ID
	mustRun(t, "add", "Second")
	mustRun(t, "add", "Different", "--project", "other", "-p", "0")
	mustRun(t, "add", "Unassigned", "--global")
	mustRun(t, "project", "rename", "client", "events")
	s := projectBackend{testDB(t), registry(t)}
	tasks, e := s.List(filter{Project: "events"})
	if e != nil || len(tasks) != 2 || tasks[0].Title != "Legacy" || tasks[1].ProjectID != id || tasks[0].Project != "events" {
		t.Fatalf("lost tasks: %#v (%v)", tasks, e)
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "--global"}, ""}, {[]string{"ready"}, id}, {[]string{"blocked"}, id}, {[]string{"review"}, id},
		{[]string{"next", "--claim"}, id}, {[]string{"next", "--claim", "--global"}, ""}, {[]string{"next", "--claim", "--project", "other"}, c.find("other").ID},
	} {
		cmd, err := parse(test.args[0], test.args[1:])
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.scope(s.catalog, "local"); err != nil {
			t.Fatal(err)
		}
		if cmd.filter.Project != test.want || cmd.name == "claim-next" && cmd.body["project"] != test.want {
			t.Fatal(test.args)
		}
	}
	if _, err := parse("next", []string{"--claim", "--global", "--project", "other"}); err == nil {
		t.Fatal("ambiguous flags")
	}
}

func TestRemoteUsesProjectUUID(t *testing.T) {
	home := isolated(t)
	mustRun(t, "project", "create", "private-name")
	mustRun(t, "project", "link", "private-name")
	id := registry(t).Projects[0].ID
	t.Setenv("WT_MODE", "remote")
	mustRun(t, "context", "--json")
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		packet := r.RequestURI + string(b)
		if strings.Contains(packet, home) || strings.Contains(packet, "private-name") || !strings.Contains(packet, id) {
			t.Error("wrong project or local path disclosed")
		}
		if r.Method == "GET" {
			fmt.Fprint(w, "[]")
			return
		}
		var body map[string]any
		if json.Unmarshal(b, &body) != nil || body["project"] != id {
			t.Error("missing project")
		}
		fmt.Fprintf(w, `{"project":%q,"id":"wt-0123456789","status":"open"}`, id)
	}))
	defer server.Close()
	t.Setenv("WT_URL", server.URL)
	t.Setenv("WT_TOKEN", "test")
	mustRun(t, "add", "Remote")
	mustRun(t, "ready")
	mustRun(t, "next", "--claim")
	server.Close()
	if calls != 3 {
		t.Fatal("wrong request count")
	}
	if _, err := os.Stat(filepath.Join(home, ".worktutor", "tasks.db")); !os.IsNotExist(err) {
		t.Fatal("remote mode opened SQLite")
	}
}

// Exercise an existing linked worktree without creating or changing Git state.
func TestLinkedWorktree(t *testing.T) {
	primary, linked := os.Getenv("WT_TEST_PRIMARY"), os.Getenv("WT_TEST_LINKED")
	if primary == "" || linked == "" {
		t.Skip("set WT_TEST_PRIMARY and WT_TEST_LINKED for the real worktree test")
	}
	isolated(t)
	mustRun(t, "project", "create", "main")
	mustRun(t, "project", "link", "main", primary)
	mustRun(t, "project", "create", "override")
	mustRun(t, "project", "link", "override", filepath.Dir(linked))
	t.Chdir(linked)
	checkCurrent(t, "", "main", "git-worktree")
	mustRun(t, "project", "link", "override")
	checkCurrent(t, "", "override", "folder")
	mustRun(t, "project", "unlink")
	checkCurrent(t, "", "main", "git-worktree")
}
