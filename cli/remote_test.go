package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemotePagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks" || r.Header.Get("Authorization") != "Bearer test" || r.URL.Query().Get("project") != "A & B" {
			t.Error("bad request")
		}
		switch r.URL.Query().Get("offset") {
		case "0":
			fmt.Fprint(w, "["+strings.Repeat("{},", 199)+"{}]")
		case "200":
			fmt.Fprint(w, "[{}]")
		default:
			t.Error("unexpected page")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	client, err := newRemote(server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := client.List(filter{Project: "A & B"})
	if err != nil || len(tasks) != 201 {
		t.Fatal("pagination", err)
	}
}

func TestNoCredentialRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			t.Error("redirect followed")
		}
		http.Redirect(w, r, "/other", 302)
	}))
	defer server.Close()
	client, err := newRemote(server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.List(filter{}); err == nil {
		t.Fatal("accepted redirect")
	}
}

func TestReadOnlyUI(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	s := testDB(t)
	if _, err := add(s.DB, "owner", Task{Title: "<script>bad()</script>"}); err != nil {
		t.Fatal(err)
	}
	handler := backlog(s, "localhost")
	for _, test := range []struct {
		method, url string
		status      int
	}{
		{"GET", "http://localhost/", 200}, {"POST", "http://localhost/", 404}, {"GET", "http://other/", 404},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(test.method, test.url, nil))
		if w.Code != test.status {
			t.Fatal(w.Code)
		}
		if w.Code == 200 && (!strings.Contains(w.Body.String(), "&lt;script&gt;") || !strings.Contains(w.Body.String(), "</html>")) {
			t.Fatal("unsafe or truncated backlog")
		}
	}
}

func TestOrderFilters(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	s := testDB(t)
	for _, item := range []Task{{Title: "A request"}, readyTask("An order")} {
		if _, err := add(s.DB, "owner", item); err != nil {
			t.Fatal(err)
		}
	}
	handler := backlog(s, "localhost")
	for _, tc := range []struct{ status, want, omit string }{
		{"captured", "worktutor prepare wt-", "An order"},
		{"open", "<dt>Quality</dt><dd>Test quality</dd>", "A request"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/?status="+tc.status, nil))
		html := w.Body.String()
		if w.Code != 200 || !strings.Contains(html, tc.want) || strings.Contains(html, tc.omit) || !strings.Contains(html, ">Idea</option>") {
			t.Fatal("wrong queue", tc.status)
		}
	}
}
