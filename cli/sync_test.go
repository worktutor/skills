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
	"sync/atomic"
	"testing"
)

func TestSyncNeedsConsent(t *testing.T) {
	home := isolated(t)
	status := readOutput(t, "sync", "status", "--json")
	if !strings.Contains(status, `"enabled":false`) {
		t.Fatal(status)
	}
	if _, err := os.Stat(filepath.Join(home, ".worktutor")); !os.IsNotExist(err) {
		t.Fatal("status created files")
	}
	if err := run([]string{"sync", "on"}); err == nil {
		t.Fatal("enabled without login")
	}
	mustRun(t, "sync", "off")
	config := filepath.Join(home, ".worktutor", "config.toml")
	data, err := os.ReadFile(config)
	if err != nil || !strings.Contains(string(data), "sync = false") {
		t.Fatal(string(data), err)
	}
	if err = os.WriteFile(config, []byte("sync = true\nunknown = true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if on, err := syncEnabled(); on || err == nil {
		t.Fatal("unexpected setting enabled sync")
	}
	mustRun(t, "add", "Keep this offline")
	if !strings.Contains(readOutput(t, "list"), "Keep this offline") {
		t.Fatal("bad config blocked a local edit")
	}
}

type testBatch struct {
	Source string           `json:"source"`
	Rows   []map[string]any `json:"rows"`
}

func TestSyncRetriesAndPinsLogin(t *testing.T) {
	home := isolated(t)
	var requests atomic.Int32
	var failure atomic.Bool
	var last atomic.Value
	token := "wt1_" + nonce()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/api/v1/tasks/sync" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("bad upload")
		}
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), home) || strings.Contains(string(data), token) || strings.Contains(string(data), `"claim"`) {
			t.Error("private metadata in upload")
		}
		var b testBatch
		if json.Unmarshal(data, &b) != nil || len(b.Rows) < 1 || len(b.Rows) > 25 || b.Source == "" {
			t.Error("invalid batch")
			w.WriteHeader(400)
			return
		}
		last.Store(b)
		if failure.Load() {
			w.WriteHeader(503)
			return
		}
		json.NewEncoder(w).Encode(params{"source": b.Source, "cursor": b.Rows[len(b.Rows)-1]["revision"]})
	}))
	defer server.Close()
	if err := storeConnection(connection{server.URL, token}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WT_TOKEN", "do-not-use")
	t.Setenv("WT_URL", "http://127.0.0.1:1")
	var task Task
	if err := json.Unmarshal([]byte(readOutput(t, "add", "Plan", "--json")), &task); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "sync")
	if requests.Load() != 0 {
		t.Fatal("implicit upload")
	}
	mustRun(t, "sync", "on")
	first := last.Load().(testBatch)
	if first.Rows[0]["key"] != task.ID {
		t.Fatal(first)
	}
	mustRun(t, "sync")
	mustRun(t, "list")
	if requests.Load() != 1 {
		t.Fatal("unchanged task sent again")
	}
	failure.Store(true)
	mustRun(t, "note", task.ID, "Check the date")
	if got := readOutput(t, "sync", "status", "--json"); !strings.Contains(got, `"pending":1`) {
		t.Fatal(got)
	}
	if got := readOutput(t, "show", task.ID, "--json"); !strings.Contains(got, "Check the date") {
		t.Fatal("lost local note")
	}
	failure.Store(false)
	mustRun(t, "sync")
	batch := last.Load().(testBatch)
	if batch.Source != first.Source || !strings.Contains(batch.Rows[0]["latest_note"].(string), "Check the date") || requests.Load() != 3 {
		t.Fatal(batch)
	}
	mustRun(t, "sync", "off")
	mustRun(t, "add", "Next week")
	if requests.Load() != 3 {
		t.Fatal("upload after off")
	}
	if err := os.WriteFile(filepath.Join(home, ".worktutor", "config.toml"), []byte("sync = true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "sync")
	if requests.Load() != 4 || len(last.Load().(testBatch).Rows) != 1 {
		t.Fatal("missed offline edit")
	}
	file, _ := connectionFile()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := storeConnection(connection{server.URL, "wt1_" + nonce()}); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", "Do not transfer to another login")
	if err := run([]string{"sync"}); err == nil || requests.Load() != 4 {
		t.Fatal("wrong account")
	}
}

func TestSyncBatchConfirmation(t *testing.T) {
	isolated(t)
	db := testDB(t)
	for i := 0; i < 52; i++ {
		if _, err := add(db.DB, "owner", Task{Title: fmt.Sprintf("Task %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	var calls, received atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b testBatch
		if json.NewDecoder(r.Body).Decode(&b) != nil || len(b.Rows) == 0 || len(b.Rows) > 25 {
			t.Error("invalid batch")
			w.WriteHeader(400)
			return
		}
		if calls.Add(1) == 2 {
			fmt.Fprint(w, `{"source":"wrong","cursor":1000}`)
			return
		}
		received.Add(int32(len(b.Rows)))
		json.NewEncoder(w).Encode(params{"source": b.Source, "cursor": b.Rows[len(b.Rows)-1]["revision"]})
	}))
	defer server.Close()
	if err := storeConnection(connection{server.URL, "wt1_" + nonce()}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"sync", "on"}); err == nil {
		t.Fatal("accepted an invalid confirmation")
	}
	if s := syncStatus(db.DB); s.Pending != 27 {
		t.Fatal(s)
	}
	mustRun(t, "sync")
	if s := syncStatus(db.DB); s.Pending != 0 || received.Load() != 52 || calls.Load() != 4 {
		t.Fatal(s)
	}
}
