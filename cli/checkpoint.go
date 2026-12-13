package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// Odd generations use one local database. The following even generation
// belongs to one site. A handback must be the last decision at that site.
func checkEpochs(all []changeRecord) (int64, error) {
	gen := int64(1)
	for _, r := range all {
		switch r.Action {
		case "transfer":
			if gen%2 != 1 {
				return 0, errors.New("duplicate site transfer")
			}
			gen++
		case "handback":
			if gen%2 != 0 {
				return 0, errors.New("unexpected handback")
			}
			gen++
		}
		if r.Generation != gen {
			return 0, errors.New("unexpected authority generation")
		}
	}
	return gen, nil
}
func localEpoch(tx *sql.Tx, project string) (int64, error) {
	var gen int64
	err := tx.QueryRow("SELECT coalesce((SELECT generation FROM local_epochs WHERE project=?),1)", project).Scan(&gen)
	return gen, err
}

func orderDelta(project string, base, incoming []changeRecord) ([]changeRecord, error) {
	anchors := map[string]bool{}
	for _, r := range base {
		anchors[r.Hash] = true
	}
	var add []changeRecord
	for _, r := range incoming {
		if r.Project != project || r.check() != nil {
			return nil, errors.New("invalid incoming change")
		}
		if !anchors[r.Hash] {
			add = append(add, r)
		}
	}
	all, _, e := sortEvents(project, add, anchors)
	return all, e
}

// Load only the current task versions, any receipt for the requested
// operation, relevant proposal parents and the current head. Historical
// work stays in PostgreSQL. The key and context come from the locked row.
func projectedDecision(db *sql.DB, tx *sql.Tx, in siteInput) (decision, error) {
	var out decision
	msg := in.Client
	gen := in.Generation
	if gen < 2 || gen%2 != 0 || len(in.Heads) != 1 || in.Cursor < 1 {
		return out, errors.New("invalid site checkpoint")
	}
	seen := map[string]bool{}
	state := projection{}
	for _, r := range in.Snapshot {
		var c content
		if r.check() != nil || r.Project != msg.Project || r.Generation > gen || json.Unmarshal([]byte(r.Payload), &c) != nil || c.State == nil || c.State.ID != r.Task || c.State.Project != r.Project || c.State.Generation != r.Generation || c.State.Claim != "" || state[r.Task].State != nil {
			return out, errors.New("invalid saved task")
		}
		state[r.Task] = c
	}
	base := append(slices.Clone(in.Snapshot), in.History...)
	for _, r := range base {
		if seen[r.Hash] {
			continue
		}
		if r.check() != nil || r.Project != msg.Project {
			return out, errors.New("invalid saved operation")
		}
		if _, e := tx.Exec("INSERT INTO changes VALUES(?,?,?,?)", r.Hash, r.Project, r.Op, encode(r)); e != nil {
			return out, e
		}
		seen[r.Hash] = true
	}
	if !seen[in.Heads[0]] {
		return out, errors.New("missing site head")
	}
	if _, e := tx.Exec("INSERT INTO heads VALUES(?,?)", msg.Project, in.Heads[0]); e != nil {
		return out, e
	}
	if e := restore(tx, base, state, in.Secret); e != nil {
		return out, e
	}
	switch msg.Mode {
	case "act":
		q := msg.Request
		if q == nil || len(msg.Events) > 0 {
			return out, errors.New("invalid operation")
		}
		if e := normalize(q, msg.Project); e != nil {
			return out, e
		}
		t, e := executeChange(tx, *q, msg.Project, in.Policy, gen)
		if e != nil {
			if !errors.Is(e, errSavedLate) {
				return out, e
			}
			out.Answer.Error = e.Error()
		}
		out.Answer.Task = t
	case "reconcile":
		if e := mergeProposals(tx, msg.Project, base, msg.Events, in.Secret, gen); e != nil {
			return out, e
		}
	case "disconnect":
		if len(msg.Events) > 0 || msg.Cursor != in.Cursor || msg.Head != in.Heads[0] {
			return out, errors.New("sync this project before handback")
		}
		for _, c := range state {
			if c.State.Expires != 0 || c.Lease != "" || c.State.Effect {
				return out, errors.New("settle all outstanding claims and effects first")
			}
		}
		q := request{Op: mac(in.Secret, "handback"), Device: hash(in.Secret), Session: hash("site"), Body: params{"agent": "site"}}
		if _, e := record(tx, q.event(msg.Project, "", gen+1, "handback", content{})); e != nil {
			return out, e
		}
	default:
		return out, errors.New("invalid checkpoint command")
	}
	if e := tx.Commit(); e != nil && !errors.Is(e, sql.ErrTxDone) {
		return out, e
	}
	newTx, e := db.Begin()
	if e != nil {
		return out, e
	}
	defer newTx.Rollback()
	tips, e := heads(newTx, msg.Project)
	if e != nil || len(tips) != 1 {
		return out, errors.New("invalid resulting head")
	}
	out.Answer = answer{Policy: in.Policy, Heads: tips, Task: out.Answer.Task, Error: out.Answer.Error}
	out.Append = []changeRecord{}
	out.Rows = []params{}
	records, e := loadRecords(newTx, msg.Project)
	if e != nil {
		return out, e
	}
	touched := map[string]bool{}
	for _, r := range records {
		if seen[r.Hash] {
			continue
		}
		if !shareable(r) {
			return out, errors.New("check for secrets and machine paths")
		}
		out.Append = append(out.Append, r)
		var c content
		if e = json.Unmarshal([]byte(r.Payload), &c); e != nil {
			return out, e
		}
		if c.State != nil {
			touched[r.Task] = true
		}
	}
	out.Answer.Cursor = in.Cursor + int64(len(out.Append))
	for id := range touched {
		t, e := get(newTx, id)
		if e != nil {
			return out, e
		}
		out.Rows = append(out.Rows, copyFields(t, out.Answer.Cursor))
	}
	return out, nil
}

type syncPoint struct {
	Account, Login string
	Cursor         int64
	Head           string
}

func savePoint(tx *sql.Tx, project string, pin syncPoint, out answer) error {
	_, e := tx.Exec("INSERT OR REPLACE INTO checkpoints VALUES(?,?,?,?,?)", project, pin.Account, pin.Login, out.Cursor, out.Heads[0])
	return e
}

// Apply a contiguous, verified suffix without reading the entire journal.
// A fork or a pending local proposal goes through the full graph verifier.
func applyLinear(tx *sql.Tx, project string, pin syncPoint, out answer) (bool, error) {
	if out.Cursor-pin.Cursor != int64(len(out.Events)) {
		return false, nil
	}
	gen, e := localEpoch(tx, project)
	if e != nil {
		return false, e
	}
	previous := pin.Head
	state := projection{}
	for _, r := range out.Events {
		if r.Project != project || r.check() != nil || r.Generation != gen+1 {
			return false, errors.New("invalid change in site response")
		}
		if !slices.Equal(r.Parents, []string{previous}) || isProposal(r.Action) || r.Action == "transfer" || r.Action == "handback" || r.Action == "moved" {
			return false, nil
		}
		previous = r.Hash
		var c content
		if e = json.Unmarshal([]byte(r.Payload), &c); e != nil {
			return false, e
		}
		if t := c.State; t != nil {
			if t.Project != project || t.ID != r.Task || t.Generation != r.Generation || t.Claim != "" || t.Revision < 1 || t.Number < 0 {
				return false, errors.New("invalid task version")
			}
			prior := state[r.Task].State
			if prior == nil {
				old, err := get(tx, r.Task)
				if err != nil {
					return false, nil
				}
				prior = &old
			}
			if t.Number < prior.Number || t.Revision < prior.Revision {
				return false, errors.New("older task version received")
			}
			if !slices.Equal(t.Depends, prior.Depends) || t.Parent != prior.Parent {
				return false, nil
			}
			state[r.Task] = c
		}
	}
	if previous != out.Heads[0] {
		return false, errors.New("missing events before site head")
	}
	if len(out.Events) > 0 {
		if e = restore(tx, out.Events, state, ""); e != nil {
			return false, e
		}
		for _, r := range out.Events {
			if e = storeRecord(tx, r); e != nil {
				return false, e
			}
			var c content
			if e = json.Unmarshal([]byte(r.Payload), &c); e != nil {
				return false, e
			}
			if _, e = tx.Exec("INSERT INTO events(task,at,action,actor,note) VALUES(?,?,?,?,?)", r.Task, r.At, r.Action, r.Actor, c.Note); e != nil {
				return false, e
			}
		}
	}
	return true, savePoint(tx, project, pin, out)
}
