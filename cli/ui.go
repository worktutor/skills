package main

import (
	_ "embed"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed ui.html
var page string

//go:embed ui.css
var style string

var phases = [][2]string{{"", "Unfinished"}, {"all", "All work"}, {"tree", "Task tree"}, {"captured", "Idea"}, {"open", "Ready"}, {"active", "In progress"}, {"blocked", "Waiting"}, {"deferred", "Later"}, {"review", "Your review"}, {"closed", "Finished"}}

func (t Task) Phase() string {
	for _, phase := range phases {
		if t.Status == phase[0] {
			return phase[1]
		}
	}
	return t.Status
}

var view = template.Must(template.New("tasks").Parse(page))

func (t Task) OrderTerms() [][2]string {
	if !prepared(t.Description, t.Limits, t.Check) {
		return nil
	}
	rows := [][2]string{}
	for _, line := range strings.Split(t.Description, "\n")[1:] {
		key, value, _ := strings.Cut(line, ": ")
		rows = append(rows, [2]string{key, value})
	}
	return append(rows, [2]string{"Quality", t.Check}, [2]string{"Limits", t.Limits})
}

func (t Task) PlannedResult() string {
	for _, term := range t.OrderTerms() {
		if term[0] == "Result" {
			return term[1]
		}
	}
	if t.Description != "" {
		return t.Description
	}
	return "Agree on the result before work starts."
}

// Include every local project, even if its first task is on a later page.
// For the website use only the names already returned in the current result.
func projectOptions(s backend, items []treeRow, selected string) []string {
	names := map[string]bool{}
	if selected != "" {
		names[selected] = true
	}
	for _, item := range items {
		if item.Project != "" {
			names[item.Project] = true
		}
	}
	var registry catalog
	if scoped, ok := s.(projectBackend); ok {
		registry = scoped.catalog
		s = scoped.backend
	}
	if store, ok := s.(local); ok {
		rows, err := store.Query("SELECT DISTINCT project FROM tasks WHERE project<>''")
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var key string
				if rows.Scan(&key) == nil {
					if p := registry.find(key); p != nil && p.ID == key {
						key = p.Slug
					}
					names[key] = true
				}
			}
		}
	}
	result := make([]string, 0, len(names))
	for key := range names {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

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
		items, err := viewRows(s, f)
		if err != nil {
			http.Error(w, "Cannot load tasks. Check the connection and filters.", 502)
			return
		}
		link := func(status string, offset int) string {
			v := url.Values{"project": {f.Project}, "search": {f.Search}, "status": {status}, "offset": {strconv.Itoa(offset)}}
			return "/?" + v.Encode()
		}
		mode := "This computer"
		base := s
		if scoped, ok := s.(projectBackend); ok {
			base = scoped.backend
		}
		if _, remoteMode := base.(*remote); remoteMode {
			mode = "Online list"
		}
		data := map[string]any{"Projects": projectOptions(s, items, f.Project), "Tasks": items[:min(len(items), 50)], "Filter": f, "Mode": mode, "Tabs": phases, "CSS": template.CSS(style), "Link": link, "First": offset + 1, "Last": offset + min(len(items), 50)}
		if store, ok := base.(local); ok {
			data["Sync"] = syncStatus(store.DB).Label
			project := f.Project
			if scoped, ok := s.(projectBackend); ok {
				project = scoped.key(project)
			}
			var active, pending int
			if store.QueryRow("SELECT count(*) FROM authority WHERE mode='site' AND (?='' OR project=?)", project, project).Scan(&active) == nil && active > 0 {
				data["Sync"] = "Site claims · Local snapshot"
				if store.QueryRow("SELECT count(*) FROM changes JOIN pending USING(hash) WHERE (?='' OR project=?)", project, project).Scan(&pending) == nil && pending > 0 {
					data["Sync"] = fmt.Sprintf("Site claims · %d queued · Run worktutor sync in the project", pending)
				}
			}
		}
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

// Build the outline before paging so a branch keeps its position across pages.
// Search keeps the ancestors of matching rows for context.
func viewRows(s backend, f filter) ([]treeRow, error) {
	if f.Status != "tree" {
		tasks, err := s.List(f)
		if err != nil {
			return nil, err
		}
		rows := make([]treeRow, len(tasks))
		for i, t := range tasks {
			rows[i].Task = t
		}
		return rows, nil
	}
	tasks, err := s.List(filter{Project: f.Project, Status: "all"})
	if err != nil {
		return nil, err
	}
	rows := outline(tasks, false)
	if f.Search != "" {
		term := strings.ToLower(f.Search)
		keep := map[string]bool{}
		for i := len(rows) - 1; i >= 0; i-- {
			t := rows[i].Task
			if keep[t.ID] || strings.Contains(strings.ToLower(t.Title+" "+t.Description+" "+t.Project+" "+t.ID), term) {
				keep[t.ID] = true
				keep[t.Parent] = true
			}
		}
		matches := rows[:0]
		for _, row := range rows {
			if keep[row.ID] {
				matches = append(matches, row)
			}
		}
		rows = matches
	}
	start := min(len(rows), f.Offset)
	return rows[start:min(len(rows), start+f.Limit)], nil
}
