package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type projection map[string]content

// The authority serializes all state changes. Independent proposals may
// branch, but only an authority decision can change the task projection.
func replay(events []changeRecord, closed bool) (projection, error) {
	state := projection{}
	last := ""
	ancestors := map[string]bool{}
	for _, r := range events {
		var c content
		if json.Unmarshal([]byte(r.Payload), &c) != nil {
			return nil, errors.New("bad event payload")
		}
		follows := last == ""
		for _, parent := range r.Parents {
			if ancestors[parent] {
				follows = true
			}
		}
		if isProposal(r.Action) {
			if c.State != nil {
				return nil, errors.New("proposal cannot set state")
			}
			ancestors[r.Hash] = follows
			continue
		}
		if !follows {
			return nil, errors.New("conflicting authority histories")
		}
		last = r.Hash
		ancestors = map[string]bool{last: true}
		if r.Action == "moved" {
			delete(state, r.Task)
			continue
		}
		if c.State == nil {
			continue
		}
		t := c.State
		if t.Project != r.Project || t.ID != r.Task || t.Claim != "" || t.Revision < 1 || t.Number < 0 || t.Generation != r.Generation ||
			(t.Expires != 0 && c.Lease == "" && t.Number != 0) {
			return nil, errors.New("invalid task in history")
		}
		if prev := state[t.ID].State; prev != nil && (prev.Number > t.Number || prev.Revision > t.Revision) {
			return nil, errors.New("task version went backwards")
		}
		state[r.Task] = c
	}
	for _, tree := range []bool{false, true} {
		seen := map[string]int{}
		var visit func(string) error
		visit = func(id string) error {
			if seen[id] == 1 {
				return errors.New("dependency or parent cycle")
			}
			if seen[id] == 2 {
				return nil
			}
			t := state[id].State
			if t == nil {
				if !closed && !tree {
					return nil
				}
				return errors.New("project has an external or missing link")
			}
			seen[id] = 1
			refs := t.Depends
			if tree {
				refs = nil
				if t.Parent != "" {
					refs = []string{t.Parent}
				}
			}
			for _, other := range refs {
				if err := visit(other); err != nil {
					return err
				}
			}
			seen[id] = 2
			return nil
		}
		for id := range state {
			if e := visit(id); e != nil {
				return nil, e
			}
		}
	}
	return state, nil
}

func compareProjection(tx *sql.Tx, project string, state projection) error {
	ids, err := stringsFrom(tx, "SELECT id FROM tasks WHERE project=?", project)
	if err != nil {
		return err
	}
	if len(ids) != len(state) {
		return errors.New("task count differs from history")
	}
	for _, id := range ids {
		got, e := snapshot(tx, id)
		if e != nil {
			return e
		}
		if expected := state[id].State; expected != nil && got.State.Evidence != expected.Evidence {
			got.State.Evidence = portableEvidence(got.State.Evidence)
		}
		if encode(got.State) != encode(state[id].State) || got.Lease != state[id].Lease {
			return fmt.Errorf("task %s differs from history", id)
		}
	}
	return nil
}

// Restore derived rows only. Retain the local event log and operation IDs.
// A replica never gets the secret used to mint site claims.
func restore(tx *sql.Tx, events []changeRecord, state projection, key string) error {
	if _, e := tx.Exec("PRAGMA defer_foreign_keys=on"); e != nil {
		return e
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, r := range events {
		if !seen[r.Task] && state[r.Task].State != nil {
			ids = append(ids, r.Task)
			seen[r.Task] = true
		}
		if key != "" && (r.Action == "claim" || r.Action == "claim-next") {
			if _, e := tx.Exec("INSERT OR IGNORE INTO grants VALUES(?,?,?)", hash(mac(key, "claim:"+r.Op)), r.Task, r.Session); e != nil {
				return e
			}
		}
	}
	for _, id := range ids {
		c := state[id]
		t := c.State
		digest := ""
		if c.Lease != "" && key != "" {
			digest = hash(mac(key, "claim:"+c.Lease))
		}
		if c.Lease == "" && t.Expires != 0 && key != "" && t.Generation == 1 {
			// A v3 claim predates reproducible grants. Never invent a replacement.
			_ = tx.QueryRow("SELECT claim_hash FROM tasks WHERE id=? AND number=0", id).Scan(&digest)
			if digest == "" && t.Expires > clock() {
				return errors.New("wait for the legacy claim to expire")
			}
		}
		evidence := t.Evidence
		if strings.Contains(evidence, "[local WorkTutor ") {
			var original string
			if err := tx.QueryRow("SELECT evidence FROM tasks WHERE id=? AND project=?", id, t.Project).Scan(&original); err == nil && portableEvidence(original) == evidence {
				evidence = original
			}
		}
		res, e := tx.Exec(`INSERT INTO tasks(id,title,project,priority,description,limits_text,check_text,state,evidence,assignee,claim_hash,expires,created,updated,parent,labels,due,defer_until,revision,number,generation,session,lease_op,effect,last_note)
   VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,nullif(?,''),?,?,?,?,?,?,?,?,?,?)
   ON CONFLICT(id) DO UPDATE SET title=excluded.title,priority=excluded.priority,description=excluded.description,
   limits_text=excluded.limits_text,check_text=excluded.check_text,state=excluded.state,evidence=excluded.evidence,
   assignee=excluded.assignee,claim_hash=excluded.claim_hash,expires=excluded.expires,created=excluded.created,
   updated=excluded.updated,parent=excluded.parent,labels=excluded.labels,due=excluded.due,defer_until=excluded.defer_until,
   revision=excluded.revision,number=excluded.number,generation=excluded.generation,session=excluded.session,
   lease_op=excluded.lease_op,effect=excluded.effect,last_note=excluded.last_note WHERE tasks.project=excluded.project`,
			id, t.Title, t.Project, t.Priority, t.Description, t.Limits, t.Check, t.Status, evidence, t.Assignee, digest, t.Expires, t.Created, t.Updated, t.Parent, encode(t.Labels), t.Due, t.DeferUntil, t.Revision, t.Number, t.Generation, t.Session, c.Lease, t.Effect, t.LatestNote)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return errors.New("task belongs to another project")
		}
		if _, e = tx.Exec("DELETE FROM deps WHERE task=?", id); e != nil {
			return e
		}
		for _, ref := range t.Depends {
			if _, e = tx.Exec("INSERT INTO deps VALUES(?,?)", id, ref); e != nil {
				return e
			}
		}
		if c.Lease != "" && key != "" {
			if e = guard(tx, id); e != nil {
				return e
			}
		}
	}
	return nil
}
func historyCommand(cmd string, args []string) error {
	args = slices.DeleteFunc(args, func(s string) bool { return s == "--json" })
	if len(args) != 1 && !(len(args) == 3 && args[1] == "--head" && (cmd == "audit" || cmd == "rebuild")) {
		return errors.New("supply one project")
	}
	file, e := projectFile()
	if e != nil {
		return e
	}
	registry, e := readCatalog(file)
	if e != nil {
		return e
	}
	project := registry.key(args[0])
	if project == "-" {
		project = ""
	}
	db, e := openDB()
	if e != nil {
		return e
	}
	defer db.Close()
	switch cmd {
	case "connect", "cancel-connect", "disconnect", "join", "reconcile":
		if !slugPattern.MatchString(project) {
			return errors.New("use a project slug or ID")
		}
		if e = exchange(db, cmd, project, nil); e != nil {
			return e
		}
	}
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	b, e := bound(tx, project)
	if e != nil {
		return e
	}
	if cmd == "policy" {
		var p Policy
		if b.Mode == "local" {
			p, e = policyFor(project)
		} else {
			e = json.Unmarshal([]byte(b.Policy), &p)
		}
		if e != nil {
			return e
		}
		fmt.Println(encode(params{"authority": b.Mode, "project": project, "policy": p}))
		return nil
	}
	records, tips, e := audit(tx, project)
	if e != nil {
		return e
	}
	if len(args) == 3 && strings.Join(tips, ",") != args[2] {
		return errors.New("trusted heads do not match")
	}
	if _, e = checkEpochs(records); e != nil {
		return e
	}
	if cmd == "changes" {
		fmt.Println(encode(records))
		return nil
	}
	state, e := replay(records, b.Mode != "local")
	if e != nil {
		return e
	}
	if cmd == "rebuild" {
		key := ""
		if b.Mode == "local" {
			if e = tx.QueryRow("SELECT secret FROM identity").Scan(&key); e != nil {
				return e
			}
		}
		if e = restore(tx, records, state, key); e != nil {
			return e
		}
	}
	if e = compareProjection(tx, project, state); e != nil {
		return e
	}
	var pending int
	if e = tx.QueryRow("SELECT count(*) FROM pending JOIN changes USING(hash) WHERE project=?", project).Scan(&pending); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	fmt.Println(encode(params{"events": len(records), "tasks": len(state), "heads": tips, "authority": b.Mode, "pending": pending, "project": project}))
	return nil
}
