package main

import (
	_ "embed"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

//go:embed ui.html
var page string

var view = template.Must(template.New("tasks").Parse(page))

func serveUI(s backend) error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	host := l.Addr().String()
	fmt.Printf("WorkTutor Tasks: http://%s/  (Ctrl+C to stop)\n", host)
	server := http.Server{Handler: backlog(s, host), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second}
	return server.Serve(l)
}

func backlog(s backend, host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/" || r.Host != host || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		if offset < 0 || offset > 10000000 {
			offset = 0
		}
		f := filter{Status: q.Get("status"), Search: q.Get("search"), Project: q.Get("project"), Limit: 51, Offset: offset}
		items, err := s.List(f)
		if err != nil {
			http.Error(w, "Cannot load tasks. Check the connection and filters.", 502)
			return
		}
		link := func(status string, offset int) string {
			v := url.Values{"project": {f.Project}, "search": {f.Search}, "status": {status}, "offset": {strconv.Itoa(offset)}}
			return "/?" + v.Encode()
		}
		tabs := [][2]string{{"", "Backlog"}, {"open", "Ready"}, {"active", "Active"}, {"blocked", "Blocked"}, {"review", "Review"}, {"closed", "Closed"}}
		mode := "Local"
		if _, remoteMode := s.(*remote); remoteMode {
			mode = "Remote"
		}
		data := map[string]any{"Tasks": items[:min(len(items), 50)], "Filter": f, "Mode": mode, "Tabs": tabs, "Link": link, "First": offset + 1, "Last": offset + min(len(items), 50)}
		if offset > 0 {
			data["Prev"] = link(f.Status, max(offset-50, 0))
		}
		if len(items) > 50 {
			data["Next"] = link(f.Status, offset+50)
		}
		if err := view.Execute(w, data); err != nil {
			return
		}
	})
}
