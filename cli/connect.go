package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"
)

func connectedChange(db *sql.DB, tx *sql.Tx, b binding, project string, q request) (Task, error) {
	if b.Mode != "site" {
		return Task{}, errors.New("transfer pending. Repeat connect or disconnect")
	}
	switch q.Action {
	case "add", "note", "draft", "evidence":
		return queueMaterial(tx, project, q)
	case "update", "depend", "undepend", "close", "reopen", "clear-effects", "claim":
		t, e := get(tx, q.ID)
		if e != nil {
			return Task{}, e
		}
		q.Base = t.Revision
	}
	tx.Rollback()
	var result Task
	e := exchangeWithTask(db, "act", project, &q, &result)
	return result, e
}

func queueMaterial(tx *sql.Tx, project string, q request) (Task, error) {
	var t Task
	var err error
	note, _ := q.Body["note"].(string)
	if q.Action == "add" {
		for _, k := range []string{"description", "limits", "check", "due", "parent"} {
			if v, _ := q.Body[k].(string); v != "" {
				return t, errors.New("capture a title first. Prepare after reconcile")
			}
		}
		if labels, _ := q.Body["labels"].([]string); len(labels) != 0 || q.Body["priority"] != 2 {
			return t, errors.New("set labels and priority after reconcile")
		}
		note, _ = q.Body["title"].(string)
		t = Task{ID: "wt-" + q.Op[:10], Project: project, Title: note, Priority: 2}
	} else {
		t, err = get(tx, q.ID)
		if err != nil {
			return t, err
		}
	}
	localGen, e := localEpoch(tx, project)
	if e != nil {
		return Task{}, e
	}
	t.Generation = localGen + 1
	t.Status = "queued"
	r := q.event(project, t.ID, t.Generation, "propose-"+q.Action, content{Note: note, Request: q.fingerprint(), Base: t.Revision})
	if !shareable(r) {
		return Task{}, errors.New("remove secrets and machine paths before sharing")
	}
	if r, err = record(tx, r); err != nil {
		return Task{}, err
	}
	if _, err = tx.Exec("INSERT INTO pending VALUES(?)", r.Hash); err != nil {
		return Task{}, err
	}
	if err = tx.Commit(); err == nil {
		fmt.Fprintln(os.Stderr, "Queued locally. Run worktutor sync --project", project)
	}
	return t, err
}

func exchange(db *sql.DB, mode, project string, q *request) error {
	return exchangeWithTask(db, mode, project, q, nil)
}

func exchangeWithTask(db *sql.DB, mode, project string, q *request, result *Task) error {
	c, e := readConnection()
	if e != nil {
		return e
	}
	if raw := os.Getenv("WT_URL"); raw != "" && strings.TrimSuffix(raw, "/") != c.Origin {
		return errors.New("this connection belongs to a different website")
	}
	server, e := newRemote(c.Origin, c.Token)
	if e != nil {
		return e
	}
	var who struct {
		Account string
		Exists  bool
	}
	var pin syncPoint
	e = db.QueryRow("SELECT account,login,cursor,head FROM checkpoints WHERE project=?", project).Scan(&pin.Account, &pin.Login, &pin.Cursor, &pin.Head)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	if pin.Login == c.destination() && pin.Account != "" {
		who.Account = pin.Account
		who.Exists = true
	} else if e = server.request("POST", "/coordinate", params{"mode": "who", "project": project}, &who); e != nil {
		return e
	}
	if who.Account == "" {
		return errors.New("unknown account")
	}
	target := hash(c.Origin + "|" + who.Account)
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	b, e := bound(tx, project)
	if e != nil {
		return e
	}
	if b.Mode != "local" && target != b.Target {
		return errors.New("this project belongs to a different site or account")
	}
	tips, e := heads(tx, project)
	if e != nil {
		return e
	}
	var events []changeRecord
	var state projection
	if mode == "connect" || mode == "join" || mode == "disconnect" {
		events, tips, e = audit(tx, project)
		if e != nil {
			return e
		}
		state, e = replay(events, true)
		if e != nil {
			return e
		}
		if e = compareProjection(tx, project, state); e != nil {
			return e
		}
	}
	msg := packet{Protocol: 2, Mode: mode, Project: project, Account: who.Account, Request: q, Cursor: pin.Cursor, Head: pin.Head}
	switch mode {
	case "cancel-connect":
		if b.Mode != "pending" || who.Exists {
			return errors.New("cannot cancel. If the site accepted this project, run connect again")
		}
		msg.Transfer = b.Transfer
		tx.Rollback()
		var ack struct{ Cancelled string }
		if e = server.request("POST", "/coordinate", params{"client": msg}, &ack); e != nil {
			return e
		}
		if ack.Cancelled != b.Transfer {
			return errors.New("missing cancellation record")
		}
		checkpoint("cancelled")
		_, e = db.Exec("DELETE FROM authority WHERE project=? AND mode='pending' AND transfer=? AND target=?", project, b.Transfer, target)
		return e
	case "connect":
		if b.Mode == "site" {
			return errors.New("already connected. Use reconcile")
		}
		if b.Mode == "local" {
			if who.Exists {
				return errors.New("site already has this project")
			}
			if len(state) == 0 {
				return errors.New("no local tasks for this project")
			}
			for _, item := range state {
				if item.State.Effect || item.Lease != "" || item.State.Expires != 0 {
					return errors.New("release claims or check expired work with clear-effects before transfer")
				}
			}
			var outside int
			if e = tx.QueryRow("SELECT count(*) FROM deps d JOIN tasks a ON a.id=d.task JOIN tasks b ON b.id=d.prerequisite WHERE a.project<>? AND b.project=?", project, project).Scan(&outside); e != nil {
				return e
			}
			if outside != 0 {
				return errors.New("remove cross-project links before transfer")
			}
			p, err := policyFor(project)
			if err != nil {
				return err
			}
			p.Authority = "site"
			if privateText.MatchString(p.Acceptor) {
				return errors.New("check acceptor name")
			}
			b = binding{"pending", uuid.NewString(), target, encode(p)}
			if _, e = tx.Exec("INSERT INTO authority VALUES(?,?,?,?,?)", project, b.Mode, b.Transfer, target, b.Policy); e != nil {
				return e
			}
		}
		for _, r := range events {
			if !shareable(r) {
				return errors.New("history contains possible secrets or machine paths. Keep this project local")
			}
		}
		msg.Events = events
		msg.Transfer = b.Transfer
		msg.Source = b.Transfer
		var source string
		if tx.QueryRow("SELECT source FROM sync_state WHERE id=1").Scan(&source) == nil {
			msg.Source = source
		}
		if e = json.Unmarshal([]byte(b.Policy), &msg.Policy); e != nil {
			return e
		}
	case "join":
		if !who.Exists || b.Mode != "local" || len(events) != 0 {
			return errors.New("join requires a site project and an empty local project")
		}
	case "disconnect":
		if b.Transfer == "" || (b.Mode != "site" && b.Mode != "returning") {
			return errors.New("only the original computer can request handback")
		}
		if len(tips) != 1 || tips[0] != pin.Head {
			return errors.New("run sync before handback")
		}
		for _, c := range state {
			if c.State.Expires != 0 || c.Lease != "" || c.State.Effect {
				return errors.New("settle outstanding work first")
			}
		}
		msg.Transfer = b.Transfer
		b.Mode = "returning"
		if _, e = tx.Exec("UPDATE authority SET mode='returning' WHERE project=?", project); e != nil {
			return e
		}
	case "reconcile", "act":
		if b.Mode != "site" {
			return errors.New("use connect or join first")
		}
		if q != nil {
			for k, v := range q.Body {
				if k != "claim" && privateText.MatchString(encode(v)) {
					return errors.New("remove secrets and machine paths before sharing")
				}
			}
		}
	default:
		return errors.New("invalid exchange")
	}
	if mode == "reconcile" {
		raw, err := stringsFrom(tx, "SELECT body FROM changes JOIN pending USING(hash) WHERE project=? ORDER BY changes.rowid", project)
		if err != nil {
			return err
		}
		for _, body := range raw {
			var r changeRecord
			if json.Unmarshal([]byte(body), &r) != nil || r.check() != nil || r.Project != project || !isProposal(r.Action) || !shareable(r) {
				return errors.New("invalid queued change")
			}
			msg.Events = append(msg.Events, r)
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	checkpoint("frozen")
	var out answer
	if e = server.request("POST", "/coordinate", params{"client": msg}, &out); e != nil {
		return e
	}
	checkpoint("accepted")
	if out.Heads == nil {
		if out.Error != "" {
			if mode == "disconnect" {
				if _, e = db.Exec("UPDATE authority SET mode='site' WHERE project=? AND mode='returning' AND transfer=?", project, b.Transfer); e != nil {
					return e
				}
			}
			return errors.New(out.Error)
		}
		return errors.New("incomplete site response")
	}
	if out.Policy.validate() != nil || out.Policy.Authority != "site" {
		return errors.New("invalid authority policy")
	}
	if b.Mode != "local" && encode(out.Policy) != b.Policy {
		return errors.New("unexpected policy change")
	}
	pin.Account = who.Account
	pin.Login = c.destination()
	if e = receive(db, project, b, target, tips, mode, out, pin); e != nil {
		return e
	}
	if out.Error != "" {
		return errors.New(out.Error)
	}
	if result != nil {
		*result = out.Task
	}
	return nil
}

// Verify the server's complete graph against the local prefix before
// acknowledging any upload. Retain concurrent unsent proposals.
func receive(db *sql.DB, project string, b binding, target string, tips []string, mode string, out answer, pin syncPoint) error {
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	current, e := bound(tx, project)
	if e != nil {
		return e
	}
	if current != b {
		return errors.New("authority changed. Reconcile again")
	}
	if out.Cursor < 1 || out.Cursor < pin.Cursor || len(out.Heads) != 1 {
		return errors.New("invalid site checkpoint")
	}
	if (mode == "act" || mode == "reconcile") && pin.Head != "" {
		now, err := heads(tx, project)
		if err != nil {
			return err
		}
		if slices.Equal(now, []string{pin.Head}) && slices.Equal(now, tips) {
			if ok, err := applyLinear(tx, project, pin, out); err != nil {
				return err
			} else if ok {
				return tx.Commit()
			}
		}
	}
	old, now, e := audit(tx, project)
	if e != nil {
		return e
	}
	queued, e := stringsFrom(tx, "SELECT hash FROM changes JOIN pending USING(hash) WHERE project=?", project)
	if e != nil {
		return e
	}
	prior := map[string]bool{}
	var combined []changeRecord
	for _, r := range old {
		prior[r.Hash] = true
		if mode != "act" || !slices.Contains(queued, r.Hash) {
			combined = append(combined, r)
		}
	}
	full, heads, e := ordered(project, append(combined, out.Events...))
	if e != nil {
		return e
	}
	if !slices.Equal(heads, out.Heads) || len(heads) != 1 {
		if !slices.Equal(tips, now) {
			return errors.New("local history advanced. Retry with the same WT_OP")
		}
		return errors.New("incomplete site history")
	}
	gen, e := checkEpochs(full)
	if e != nil {
		return e
	}
	if gen < 2 || (gen%2 == 1) != (mode == "disconnect") {
		return errors.New("unexpected project authority")
	}
	if int64(len(full)) != out.Cursor {
		return errors.New("history length differs from site cursor")
	}
	state, e := replay(full, true)
	if e != nil {
		return e
	}
	if e = restore(tx, full, state, ""); e != nil {
		return e
	}
	for _, r := range full {
		if prior[r.Hash] {
			continue
		}
		if e = storeRecord(tx, r); e != nil {
			return e
		}
		if isProposal(r.Action) || state[r.Task].State == nil || r.Action == "initial" {
			continue
		}
		var c content
		if e = json.Unmarshal([]byte(r.Payload), &c); e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT INTO events(task,at,action,actor,note) VALUES(?,?,?,?,?)", r.Task, r.At, strings.TrimPrefix(r.Action, "legacy:"), r.Actor, c.Note); e != nil {
			return e
		}
	}
	if mode == "reconcile" {
		if _, e = tx.Exec("DELETE FROM pending WHERE hash IN (SELECT hash FROM changes WHERE project=?)", project); e != nil {
			return e
		}
	}
	if mode == "disconnect" {
		if _, e = tx.Exec("DELETE FROM authority WHERE project=?", project); e != nil {
			return e
		}
		if _, e = tx.Exec("DELETE FROM checkpoints WHERE project=?", project); e != nil {
			return e
		}
	} else {
		if _, e = tx.Exec("INSERT OR REPLACE INTO authority VALUES(?,?,?,?,?)", project, "site", b.Transfer, target, encode(out.Policy)); e != nil {
			return e
		}
		if e = savePoint(tx, project, pin, out); e != nil {
			return e
		}
		gen--
	}
	if _, e = tx.Exec("INSERT OR REPLACE INTO local_epochs VALUES(?,?)", project, gen); e != nil {
		return e
	}
	if e = compareProjection(tx, project, state); e != nil {
		return e
	}
	return tx.Commit()
}
