package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type remote struct {
	endpoint, token string
	client          *http.Client
}

func checkOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.ForceQuery {
		return errors.New("WT_URL must be the WorkTutor origin, without a path or credentials")
	}
	localOnly := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(localOnly && u.Scheme == "http") {
		return errors.New("WT_URL requires HTTPS except for localhost")
	}
	return nil
}
func newRemote(origin, token string) (*remote, error) {
	if err := checkOrigin(origin); err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New("WT_TOKEN is required in remote mode")
	}
	return &remote{strings.TrimSuffix(origin, "/") + "/api/v1/tasks", token, siteClient()}, nil
}

func (s *remote) request(method, path string, p params, out any) error {
	var body io.Reader
	if p != nil {
		b, e := json.Marshal(p)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.endpoint+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("WorkTutor request failed. Check the server before retrying: %w", err)
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var detail struct{ Error string }
		_ = dec.Decode(&detail)
		switch detail.Error {
		case "local_copy":
			return errors.New("read-only copy. Update this task on the original computer")
		case "empty":
			return errors.New("no ready tasks")
		case "not_found", "unauthorized", "conflict", "cycle", "claim", "dependent", "invalid", "parent_project", "dismissed":
			return fmt.Errorf("WorkTutor HTTP %d: %s", resp.StatusCode, detail.Error)
		default:
			return fmt.Errorf("WorkTutor HTTP %d", resp.StatusCode)
		}
	}
	if e := dec.Decode(out); e != nil {
		return fmt.Errorf("invalid WorkTutor response: %w", e)
	}
	return nil
}

func (s *remote) List(f filter) ([]Task, error) {
	v := url.Values{}
	if f.Project != "" {
		v.Set("project", f.Project)
	}
	if f.Status != "" {
		v.Set("status", f.Status)
	}
	if f.Label != "" {
		v.Set("label", f.Label)
	}
	if f.Overdue {
		v.Set("overdue", "true")
	}
	if f.Parent != "" {
		v.Set("parent", f.Parent)
	}
	if f.Under != "" {
		v.Set("under", f.Under)
	}
	if f.Search != "" {
		v.Set("search", f.Search)
	}
	out := []Task{}
	for {
		size := 200
		if f.Limit > 0 {
			size = min(size, f.Limit-len(out))
		}
		v.Set("offset", strconv.Itoa(f.Offset+len(out)))
		v.Set("limit", strconv.Itoa(size))
		var page []Task
		if err := s.request("GET", "?"+v.Encode(), nil, &page); err != nil {
			return nil, err
		}
		if (f.Parent != "" || f.Under != "") && len(page) > 0 && page[0].Children == nil {
			return nil, errors.New("the server does not support task trees")
		}
		if (f.Label != "" || f.Overdue) && len(page) > 0 && page[0].Labels == nil {
			return nil, errors.New("server does not support planning filters")
		}
		out = append(out, page...)
		if len(page) < size || f.Limit > 0 && len(out) >= f.Limit {
			return out, nil
		}
	}
}

var validKey = regexp.MustCompile("^wt-[a-f0-9]{10}$")
var errID = errors.New("invalid task ID")

func (s *remote) Show(id string) (Task, error) {
	var t Task
	if !validKey.MatchString(id) {
		return t, errID
	}
	err := s.request("GET", "/"+id, nil, &t)
	return t, err
}

func (s *remote) Change(action, id string, p params) (Task, error) {
	var t Task
	delete(p, "default_ttl")
	method, path := "POST", ""
	switch action {
	case "add":
	case "claim-next":
		path = "/claim-next"
	default:
		if !validKey.MatchString(id) {
			return t, errID
		}
		path = "/" + id
		if action == "update" {
			method = "PATCH"
		} else {
			path += "/" + action
		}
	}
	err := s.request(method, path, p, &t)
	return t, err
}

func (s *remote) History(id string, limit int) ([]event, error) {
	path := "/recap"
	if id != "" {
		if !validKey.MatchString(id) {
			return nil, errID
		}
		path = "/" + id + "/history"
	}
	var events []event
	err := s.request("GET", path+"?limit="+strconv.Itoa(limit), nil, &events)
	return events, err
}
