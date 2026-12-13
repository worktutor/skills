package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

func resolveProject(tx *sql.Tx, q request) (string, error) {
	id := q.ID
	project, _ := q.Body["project"].(string)
	if q.Action == "add" {
		id, _ = q.Body["parent"].(string)
	}
	if q.Action == "claim-next" && project == "" {
		str := func(k string) string { v, _ := q.Body[k].(string); return v }
		items, e := list(tx, filter{Claimable: true, Status: "open", Search: str("search"), Under: str("under"), Label: str("label"), Limit: 1})
		if e != nil {
			return "", e
		}
		if len(items) == 0 {
			return "", errors.New("no ready tasks")
		}
		project = items[0].Project
	}
	if id != "" {
		if err := tx.QueryRow("SELECT project FROM tasks WHERE id=?", id).Scan(&project); err != nil {
			return "", errors.New("task not found")
		}
	}
	return project, nil
}

type binding struct{ Mode, Transfer, Target, Policy string }

func bound(tx *sql.Tx, project string) (binding, error) {
	var b binding
	e := tx.QueryRow("SELECT mode,transfer,target,policy FROM authority WHERE project=?", project).Scan(&b.Mode, &b.Transfer, &b.Target, &b.Policy)
	if errors.Is(e, sql.ErrNoRows) {
		return binding{Mode: "local"}, nil
	}
	return b, e
}
func requireLocal(tx *sql.Tx, project string) error {
	b, e := bound(tx, project)
	if e != nil {
		return e
	}
	if b.Mode != "local" {
		return errors.New("this project has a separate authority")
	}
	p, e := policyFor(project)
	if e != nil {
		return e
	}
	if p.Authority != "local" {
		return errors.New("site authority required. Connect this project first")
	}
	return nil
}

func routeChange(db *sql.DB, q request) (Task, error) {
	tx, e := db.Begin()
	if e != nil {
		return Task{}, e
	}
	defer tx.Rollback()
	// Look up an old receipt before selecting the next available order.
	var old string
	prior := tx.QueryRow("SELECT project FROM changes WHERE op=?", q.Op).Scan(&old)
	if prior != nil && !errors.Is(prior, sql.ErrNoRows) {
		return Task{}, prior
	}
	if prior == nil {
		b, err := bound(tx, old)
		if err != nil {
			return Task{}, err
		}
		if b.Mode == "local" || q.Action == "add" || q.Action == "draft" || q.Action == "note" || q.Action == "evidence" {
			return receipt(tx, q)
		}
		if oldProject, _ := q.Body["project"].(string); q.Action == "claim-next" && oldProject == "" {
			return Task{}, errors.New("previous operation transferred to the site")
		}
	}
	project, e := resolveProject(tx, q)
	if e != nil {
		return Task{}, e
	}
	if prior == nil && project != old {
		return Task{}, errors.New("operation ID belongs to a different project")
	}
	b, e := bound(tx, project)
	if e != nil {
		return Task{}, e
	}
	if b.Mode != "local" {
		return connectedChange(db, tx, b, project, q)
	}
	p, e := policyFor(project)
	if e != nil {
		return Task{}, e
	}
	if p.Authority != "local" {
		return Task{}, errors.New("site authority required. Connect this project first")
	}
	if ref, ok := q.Body["prerequisite"].(string); ok {
		var other string
		if tx.QueryRow("SELECT project FROM tasks WHERE id=?", ref).Scan(&other) != nil {
			return Task{}, errors.New("unknown prerequisite")
		}
		if e = requireLocal(tx, other); e != nil {
			return Task{}, e
		}
	}
	gen, err := localEpoch(tx, project)
	if err != nil {
		return Task{}, err
	}
	return executeChange(tx, q, project, p, gen)
}

func receipt(tx *sql.Tx, q request) (Task, error) {
	var raw, key string
	if err := tx.QueryRow("SELECT body FROM changes WHERE op=?", q.Op).Scan(&raw); err != nil {
		return Task{}, err
	}
	var r changeRecord
	var c content
	if json.Unmarshal([]byte(raw), &r) != nil || r.check() != nil || json.Unmarshal([]byte(r.Payload), &c) != nil || c.Request != q.fingerprint() {
		return Task{}, errors.New("operation ID already used for another request")
	}
	if r.Action == "propose-add" {
		if t, e := get(tx, r.Task); e == nil {
			return t, nil
		}
		return Task{Title: c.Note, ID: r.Task, Project: r.Project, Status: "queued", Generation: 2}, nil
	}
	if r.Action == "late" {
		return Task{}, errSavedLate
	}
	t, e := get(tx, r.Task)
	if e != nil {
		return Task{}, e
	}
	// A duplicate acknowledgement must never tell a fenced worker to continue.
	if (r.Action == "renew" || r.Action == "effects") && !validLease(tx, q, r.Task) {
		return Task{}, errStale
	}
	if r.Action == "claim" || r.Action == "claim-next" {
		if e = tx.QueryRow("SELECT secret FROM identity").Scan(&key); e != nil {
			return Task{}, e
		}
		t.Claim = mac(key, "claim:"+r.Op)
		if !validLease(tx, request{Session: q.Session, Body: params{"claim": t.Claim}}, t.ID) {
			return Task{}, errStale
		}
	}
	return t, nil
}

func executeChange(tx *sql.Tx, q request, project string, p Policy, gen int64) (Task, error) {
	var key string
	if e := tx.QueryRow("SELECT secret FROM identity").Scan(&key); e != nil {
		return Task{}, e
	}
	if t, e := receipt(tx, q); !errors.Is(e, sql.ErrNoRows) {
		return t, e
	}
	if gen%2 == 1 && (q.Action == "draft" || q.Action == "evidence") {
		t, e := get(tx, q.ID)
		if e != nil {
			return t, e
		}
		note, _ := q.Body["note"].(string)
		if _, e = record(tx, q.event(project, t.ID, gen, q.Action, content{Note: note, Request: q.fingerprint(), Base: t.Revision})); e != nil {
			return Task{}, e
		}
		if _, e = tx.Exec("INSERT INTO events(task,at,action,actor,note) VALUES(?,?,?,?,?)", t.ID, clock(), q.Action, q.actor(), note); e != nil {
			return Task{}, e
		}
		return t, tx.Commit()
	}
	id, e := mutate(tx, q, p, key)
	if e != nil {
		if errors.Is(e, errStale) && q.Action == "submit" {
			return Task{}, saveLate(tx, q, p)
		}
		return Task{}, e
	}
	if q.Action == "verify" {
		return get(tx, id)
	}
	bump := 0
	switch q.Action {
	case "update", "depend", "undepend", "reopen":
		bump = 1
	}
	if _, e = tx.Exec("UPDATE tasks SET revision=revision+?,generation=?,updated=? WHERE id=?", bump, gen, clock(), id); e != nil {
		return Task{}, e
	}
	if q.Action == "claim" || q.Action == "claim-next" {
		if e = guard(tx, id); e != nil {
			return Task{}, e
		}
	}
	checkpoint("projection")
	t, e := get(tx, id)
	if e != nil {
		return Task{}, e
	}
	if t.Project != project {
		if gen%2 == 0 || q.Action != "update" {
			return Task{}, errors.New("connected projects cannot move orders")
		}
		if e = requireLocal(tx, t.Project); e != nil {
			return Task{}, e
		}
		other, err := localEpoch(tx, t.Project)
		if err != nil || other != gen {
			return Task{}, errors.New("cannot move tasks between different authority generations")
		}
		left := q
		left.Op = hash("move:" + q.Op)
		if _, e = record(tx, left.event(project, id, gen, "moved", content{})); e != nil {
			return Task{}, e
		}
	}
	str := func(k string) string { v, _ := q.Body[k].(string); return v }
	note := str("evidence") + str("prerequisite") + str("reason") + str("note")
	if q.Action == "add" || q.Action == "update" || q.Action == "claim" || q.Action == "claim-next" {
		note = encode(params{"title": t.Title, "project": t.Project, "description": t.Description, "limits": t.Limits, "check": t.Check, "depends": t.Depends, "parent": t.Parent, "labels": t.Labels, "due": t.Due, "defer_until": t.DeferUntil})
	}
	if _, e = tx.Exec("INSERT INTO events(task,at,action,actor,note) VALUES(?,?,?,?,?)", id, clock(), q.Action, q.actor(), note); e != nil {
		return Task{}, e
	}
	c, e := snapshot(tx, id)
	if e != nil {
		return Task{}, e
	}
	c.Note = note
	c.Request = q.fingerprint()
	if _, e = record(tx, q.event(t.Project, id, gen, q.Action, c)); e != nil {
		return Task{}, e
	}
	if q.Action == "note" {
		t.LatestNote = q.actor() + ": " + note
	}
	if q.Action == "claim" || q.Action == "claim-next" {
		t.Claim = mac(key, "claim:"+q.Op)
	}
	checkpoint("event")
	if e = tx.Commit(); e != nil {
		return Task{}, e
	}
	checkpoint("commit")
	return t, nil
}

func adoptHistory(tx *sql.Tx, from, to string) error {
	if err := requireLocal(tx, from); err != nil {
		return err
	}
	if err := requireLocal(tx, to); err != nil {
		return err
	}
	var key string
	if err := tx.QueryRow("SELECT secret FROM identity").Scan(&key); err != nil {
		return err
	}
	src, err := localEpoch(tx, from)
	if err != nil {
		return err
	}
	dest, err := localEpoch(tx, to)
	if err != nil {
		return err
	}
	if src != dest {
		return errors.New("cannot adopt across different authority generations")
	}
	ids, err := stringsFrom(tx, "SELECT id FROM tasks WHERE project=?", from)
	if err != nil {
		return err
	}
	for _, id := range ids {
		t, e := get(tx, id)
		if e != nil {
			return e
		}
		if t.Status == "active" || t.Effect {
			return errors.New("check active claims and effects before adoption")
		}
		q := request{Op: randomID(32), Device: hash(key), Session: hash("adopt"), Body: params{"agent": "local"}}
		if _, e = record(tx, q.event(from, id, src, "moved", content{})); e != nil {
			return e
		}
		if _, e = tx.Exec("UPDATE tasks SET project=?,revision=revision+1,generation=? WHERE id=?", to, dest, id); e != nil {
			return e
		}
		c, e := snapshot(tx, id)
		if e != nil {
			return e
		}
		q.Op = randomID(32)
		if _, e = record(tx, q.event(to, id, dest, "adopt", c)); e != nil {
			return e
		}
	}
	return nil
}

func isProposal(action string) bool { return strings.HasPrefix(action, "propose-") }
