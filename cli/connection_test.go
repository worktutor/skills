package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTutorPublicOnly(t *testing.T) {
	home := isolated(t)
	t.Setenv("WT_TOKEN", "task-token")
	t.Setenv("WT_MODE", "remote")
	t.Setenv("WT_PROJECT", "a-private-label")
	t.Setenv("WT_AGENT", "my-private-agent")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.RequestURI() != "/mcp" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Mcp-Method") != "tools/call" {
			t.Error("wrong request")
		}
		for _, secret := range []string{"task-token", "a-private-label", "my-private-agent", "customer details", home} {
			if strings.Contains(string(body), secret) {
				t.Error("private data sent")
			}
		}
		var rpc struct {
			Params struct {
				Name      string
				Arguments map[string]string
			}
		}
		if json.Unmarshal(body, &rpc) != nil || rpc.Params.Name != r.Header.Get("Mcp-Name") {
			t.Error("incorrect metadata")
		}
		switch rpc.Params.Name {
		case "list_lessons":
			if len(rpc.Params.Arguments) != 0 {
				t.Error("list arguments")
			}
			fmt.Fprint(w, `{"result":{"structuredContent":{"lessons":[{"slug":"goal","title":"Set a goal","position":1}]}}}`)
		case "get_lesson":
			if len(rpc.Params.Arguments) != 1 || rpc.Params.Arguments["slug"] != "goal" {
				t.Error("wrong lesson")
			}
			fmt.Fprint(w, `{"result":{"structuredContent":{"slug":"goal","title":"Set a goal","body":"Try this lesson."}}}`)
		default:
			t.Error("unexpected tool")
		}
	}))
	defer server.Close()
	t.Setenv("WT_URL", server.URL)
	if !strings.Contains(readOutput(t, "tutor", "1", "--json"), "Try this lesson.") {
		t.Fatal("missing lesson")
	}
	if err := run([]string{"tutor", "customer details"}); err == nil {
		t.Fatal("unknown lesson")
	}
	if _, err := os.Stat(filepath.Join(home, ".worktutor")); !os.IsNotExist(err) {
		t.Fatal("tutor opened the task store")
	}
}

func TestConnectedListIsSeparate(t *testing.T) {
	isolated(t)
	token := "wt1_" + nonce()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("missing credential")
		}
		switch r.URL.Path {
		case "/api/v1/tasks":
			fmt.Fprint(w, "[]")
		case "/api/v1/connection/revoke":
			w.WriteHeader(204)
		default:
			t.Error("unexpected endpoint")
		}
	}))
	defer server.Close()
	c := connection{server.URL, token}
	if err := storeConnection(c); err != nil {
		t.Fatal(err)
	}
	if err := storeConnection(c); err == nil {
		t.Fatal("overwrote a connection")
	}
	file, _ := connectionFile()
	info, _ := os.Stat(file)
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("connection permissions")
	}
	mustRun(t, "add", "Offline")
	if !strings.Contains(readOutput(t, "list"), "Offline") || calls != 0 {
		t.Fatal("local did not stay local")
	}
	if strings.TrimSpace(readOutput(t, "online", "list", "--json")) != "[]" {
		t.Fatal("wrong list")
	}
	t.Setenv("WT_URL", "https://another.invalid")
	if _, err := connectedServer(); err == nil {
		t.Fatal("accepted different host")
	}
	t.Setenv("WT_URL", "")
	mustRun(t, "logout")
	if _, err := readConnection(); err == nil || calls != 2 {
		t.Fatal("logout")
	}
	if err := run([]string{"online", "list"}); err == nil {
		t.Fatal("implicit fallback")
	}
}
func TestHomeWithSpaces(t *testing.T) {
	isolated(t)
	dir := filepath.Join(t.TempDir(), "Work #1 ?")
	if runtime.GOOS == "windows" {
		dir = filepath.Join(t.TempDir(), "Work #1")
	}
	t.Setenv("WT_HOME", dir)
	mustRun(t, "add", "Meeting", "--project", "events")
	if !strings.Contains(readOutput(t, "prime", "--project", "events"), "Meeting") {
		t.Fatal("cannot read database")
	}
	if _, err := os.Stat(filepath.Join(dir, "tasks.db")); err != nil {
		t.Fatal(err)
	}
}
