package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Only client is decoded from the HTTP body. The account lock, secret,
// accepted graph and policy belong to the site.
type packet struct {
	Protocol int            `json:"protocol,omitempty"`
	Cursor   int64          `json:"cursor,omitempty"`
	Head     string         `json:"head,omitempty"`
	Mode     string         `json:"mode"`
	Project  string         `json:"project"`
	Transfer string         `json:"transfer"`
	Account  string         `json:"account"`
	Source   string         `json:"source"`
	Known    []string       `json:"known,omitempty"`
	Events   []changeRecord `json:"events"`
	Policy   Policy         `json:"policy"`
	Request  *request       `json:"request,omitempty"`
}
type siteInput struct {
	// Computed by the site under the account lock. Never read from HTTP.
	Snapshot   []changeRecord `json:"snapshot"`
	Generation int64          `json:"generation"`
	Cursor     int64          `json:"cursor"`
	Client     packet         `json:"client"`
	Secret     string         `json:"secret"`
	Policy     Policy         `json:"policy"`
	History    []changeRecord `json:"history"`
	Heads      []string       `json:"heads"`
}
type answer struct {
	Cursor int64          `json:"cursor,omitempty"`
	Events []changeRecord `json:"events"`
	Heads  []string       `json:"heads"`
	Policy Policy         `json:"policy"`
	Task   Task           `json:"task"`
	Error  string         `json:"error,omitempty"`
}
type decision struct {
	Answer answer         `json:"answer"`
	Append []changeRecord `json:"append"`
	Rows   []params       `json:"rows"`
}

var digestPattern = regexp.MustCompile("^[a-f0-9]{64}$")
var privateText = regexp.MustCompile(`(?i)(wt1_|bearer\s|WT_(TOKEN|CLAIM|SESSION)=|/Users/|/home/|/private/|/tmp/|/var/|/Volumes/|/root/|/mnt/|/opt/|/etc/|/usr/|/srv/|/Applications/|/run/|/media/|/Library/|sk-[a-z0-9_-]{20,}|gh[pousr]_|github_pat_|AKIA[A-Z0-9]{16}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b[a-z]:[\\/]|~/|\b[0-9a-f]{64}\b)`)

func shareable(r changeRecord) bool {
	var c content
	if json.Unmarshal([]byte(r.Payload), &c) != nil {
		return false
	}
	// Never scan the cryptographic metadata as user text.
	if c.State != nil {
		c.State.Session = ""
		c.State.Claim = ""
	}
	return !privateText.MatchString(encode([]any{c.State, c.Note, r.Actor, r.Project}))
}

func normalize(q *request, project string) error {
	if !digestPattern.MatchString(q.Device) || !digestPattern.MatchString(q.Session) || !digestPattern.MatchString(q.Op) || !digestPattern.MatchString(q.Proof) || q.actor() == "" || len(q.actor()) > 100 {
		return errors.New("invalid request identity")
	}
	switch q.Action {
	case "update", "depend", "undepend", "close", "reopen", "clear-effects", "claim":
		if q.Base < 1 {
			return errors.New("order revision required")
		}
	case "claim-next":
		if q.Body["project"] != project {
			return errors.New("wrong project")
		}
	case "verify", "submit", "renew", "release", "effects":
	default:
		return errors.New("invalid authority operation")
	}
	for k, v := range q.Body {
		switch k {
		case "priority", "ttl":
			n, ok := v.(float64)
			if !ok || float64(int(n)) != n {
				return errors.New("invalid number")
			}
			q.Body[k] = int(n)
		case "labels":
			var labels []string
			if json.Unmarshal([]byte(encode(v)), &labels) != nil {
				return errors.New("bad labels")
			}
			q.Body[k] = labels
		case "default_ttl":
			if v != true {
				return errors.New("bad duration")
			}
		default:
			s, ok := v.(string)
			if !ok || len(s) > 65536 || k != "claim" && privateText.MatchString(s) {
				return errors.New("check text for private data")
			}
		}
	}
	return nil
}

func siteDecision(in siteInput) (decision, error) {
	var out decision
	msg := in.Client
	project := msg.Project
	if !slugPattern.MatchString(project) || len(in.Secret) < 32 || in.Policy.validate() != nil || in.Policy.Authority != "site" {
		return out, errors.New("invalid site configuration")
	}
	db, e := sql.Open("sqlite", ":memory:?_pragma=foreign_keys(1)")
	if e != nil {
		return out, e
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if e = initDB(db); e != nil {
		return out, e
	}
	tx, e := db.Begin()
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("UPDATE identity SET secret=?", in.Secret); e != nil {
		return out, e
	}
	if in.Snapshot != nil {
		return projectedDecision(db, tx, in)
	}
	fresh := len(in.History) == 0
	if fresh && msg.Mode != "connect" {
		return out, errors.New("no project at site")
	}
	base, tips, e := ordered(project, in.History)
	if e != nil {
		return out, e
	}
	if !slices.Equal(tips, in.Heads) {
		return out, errors.New("site heads differ from history")
	}
	known := map[string]bool{}
	for _, r := range base {
		known[r.Hash] = true
	}
	if msg.Mode == "connect" {
		for _, r := range msg.Events {
			if !shareable(r) || (!fresh && !known[r.Hash]) {
				return out, errors.New("invalid initial history")
			}
		}
		if fresh {
			base, tips, e = ordered(project, msg.Events)
			if e != nil {
				return out, e
			}
			if len(tips) != 1 {
				return out, errors.New("resolve local history before transfer")
			}
		}
	} else if msg.Mode != "reconcile" && len(msg.Events) > 0 {
		return out, errors.New("unexpected events")
	}
	gen, e := checkEpochs(base)
	if e != nil {
		return out, e
	}
	if fresh {
		if gen%2 != 1 {
			return out, errors.New("return authority to the original computer before transfer")
		}
		gen++
	}
	state, e := replay(base, true)
	if e != nil {
		return out, e
	}
	if fresh {
		if len(state) == 0 {
			return out, errors.New("empty project")
		}
		for _, c := range state {
			if c.State.Expires != 0 || c.State.Effect || c.Lease != "" {
				return out, errors.New("settle outstanding work first")
			}
		}
	}
	for _, r := range base {
		if e = storeRecord(tx, r); e != nil {
			return out, e
		}
	}
	if e = restore(tx, base, state, in.Secret); e != nil {
		return out, e
	}
	if fresh {
		marker := request{Op: mac(in.Secret, "transfer"), Device: hash(in.Secret), Session: hash("site"), Body: params{"agent": "site"}}
		if _, e = record(tx, marker.event(project, "", gen, "transfer", content{Note: encode(in.Policy)})); e != nil {
			return out, e
		}
	}
	switch msg.Mode {
	case "act":
		q := msg.Request
		if q == nil {
			return out, errors.New("missing operation")
		}
		if e = normalize(q, project); e != nil {
			return out, e
		}
		out.Answer.Task, e = executeChange(tx, *q, project, in.Policy, gen)
		if e != nil && !errors.Is(e, errSavedLate) {
			return out, e
		}
		if e != nil {
			out.Answer.Error = e.Error()
		}
		// Receipt reads and verification leave the replay transaction open.
		if e = tx.Commit(); e != nil && !errors.Is(e, sql.ErrTxDone) {
			return out, e
		}
	case "reconcile", "join", "connect":
		if msg.Mode == "reconcile" {
			if e = mergeProposals(tx, project, base, msg.Events, in.Secret, gen); e != nil {
				return out, e
			}
		}
		if e = tx.Commit(); e != nil {
			return out, e
		}
	default:
		return out, errors.New("invalid exchange")
	}
	check, e := db.Begin()
	if e != nil {
		return out, e
	}
	defer check.Rollback()
	all, heads, e := audit(check, project)
	if e != nil {
		return out, e
	}
	current, e := replay(all, true)
	if e != nil {
		return out, e
	}
	if e = compareProjection(check, project, current); e != nil {
		return out, e
	}
	out.Answer.Cursor = int64(len(all))
	out.Answer.Policy = in.Policy
	out.Answer.Heads = heads
	have := map[string]bool{}
	// Full bootstrap and the in-process reference transport.
	if msg.Cursor > 0 {
		for _, r := range in.History {
			have[r.Hash] = true
			if r.Hash == msg.Head {
				break
			}
		}
	}
	if msg.Mode == "connect" {
		for _, r := range msg.Events {
			have[r.Hash] = true
		}
	}
	for _, h := range msg.Known {
		have[h] = true
	}
	out.Append = []changeRecord{}
	out.Answer.Events = []changeRecord{}
	for _, r := range all {
		if !known[r.Hash] {
			if !shareable(r) {
				return out, errors.New("check material for secrets or machine paths")
			}
			out.Append = append(out.Append, r)
		}
		if !have[r.Hash] {
			out.Answer.Events = append(out.Answer.Events, r)
		}
	}
	tasks, e := list(check, filter{Status: "all"})
	if e != nil {
		return out, e
	}
	for _, t := range tasks {
		out.Rows = append(out.Rows, copyFields(t, int64(len(all))))
	}
	return out, nil
}

func mergeProposals(tx *sql.Tx, project string, base, incoming []changeRecord, key string, gen int64) error {
	parents := map[string]bool{}
	for _, r := range base {
		if r.Generation == gen {
			parents[r.Hash] = true
		}
	}
	all, e := orderDelta(project, base, incoming)
	if e != nil {
		return e
	}
	for _, r := range all {
		var c content
		if !slices.ContainsFunc(r.Parents, func(h string) bool { return parents[h] }) {
			return errors.New("proposal does not follow transfer")
		}
		parents[r.Hash] = true
		if !isProposal(r.Action) || r.Generation != gen || !validKey.MatchString(r.Task) || len(r.Parents) == 0 || !shareable(r) ||
			!digestPattern.MatchString(r.Op) || !digestPattern.MatchString(r.Device) || !digestPattern.MatchString(r.Session) ||
			json.Unmarshal([]byte(r.Payload), &c) != nil || c.State != nil || c.Lease != "" || c.Legacy != 0 || !digestPattern.MatchString(c.Request) || encode(c) != r.Payload || strings.TrimSpace(c.Note) == "" {
			return errors.New("only queued material is accepted")
		}
		if e = storeRecord(tx, r); e != nil {
			return e
		}
		q := request{Device: hash(key), Session: hash("site"), Op: mac(key, "merge:"+r.Hash), Body: params{"agent": r.Actor}}
		action := "review-material"
		switch r.Action {
		case "propose-add":
			if _, e = insertTask(tx, Task{ID: r.Task, Title: c.Note, Priority: 2, Project: project}); e != nil {
				return e
			}
			action = "add"
		case "propose-note", "propose-draft", "propose-evidence":
			t, err := get(tx, r.Task)
			if err != nil {
				return err
			}
			if t.Revision != c.Base {
				action = "conflict"
			} else if r.Action == "propose-note" {
				if _, e = tx.Exec("UPDATE tasks SET last_note=? WHERE id=?", r.Actor+": "+c.Note, r.Task); e != nil {
					return e
				}
				action = "note"
			}
		default:
			return errors.New("invalid proposal")
		}
		merged := content{Note: c.Note, Base: c.Base}
		if action == "note" || action == "add" {
			if _, e = tx.Exec("UPDATE tasks SET generation=?,updated=? WHERE id=?", gen, clock(), r.Task); e != nil {
				return e
			}
			merged, e = snapshot(tx, r.Task)
			if e != nil {
				return e
			}
			merged.Note = c.Note
		}
		if _, e = record(tx, q.event(project, r.Task, gen, action, merged)); e != nil {
			return e
		}
	}
	return nil
}
