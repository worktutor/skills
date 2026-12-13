package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const ledgerSchema = `
ALTER TABLE tasks ADD COLUMN last_note TEXT NOT NULL DEFAULT '';
UPDATE tasks SET last_note=coalesce((SELECT actor||': '||note FROM events WHERE task=tasks.id AND action='note' ORDER BY id DESC LIMIT 1),'');
ALTER TABLE tasks ADD COLUMN revision INTEGER NOT NULL DEFAULT 1;
ALTER TABLE tasks ADD COLUMN number INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN generation INTEGER NOT NULL DEFAULT 1;
ALTER TABLE tasks ADD COLUMN session TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN lease_op TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN effect INTEGER NOT NULL DEFAULT 0;
CREATE TABLE identity(secret TEXT NOT NULL);
INSERT INTO identity VALUES(lower(hex(randomblob(32))));
CREATE TABLE changes(hash TEXT PRIMARY KEY, project TEXT NOT NULL, op TEXT UNIQUE NOT NULL, body TEXT NOT NULL);
CREATE INDEX change_project ON changes(project);
CREATE TRIGGER immutable_update BEFORE UPDATE ON changes BEGIN SELECT RAISE(ABORT,'immutable event'); END;
CREATE TRIGGER immutable_delete BEFORE DELETE ON changes BEGIN SELECT RAISE(ABORT,'immutable event'); END;
CREATE TABLE heads(project TEXT NOT NULL,hash TEXT REFERENCES changes(hash),PRIMARY KEY(project,hash));
CREATE TABLE authority(project TEXT PRIMARY KEY,mode TEXT NOT NULL,transfer TEXT NOT NULL,target TEXT NOT NULL,policy TEXT NOT NULL);
CREATE TABLE pending(hash TEXT PRIMARY KEY REFERENCES changes(hash));
CREATE TABLE grants(digest TEXT PRIMARY KEY,task TEXT,session TEXT);
CREATE TABLE guards(id TEXT PRIMARY KEY REFERENCES tasks(id),revision INTEGER, generation INTEGER,number INTEGER,session TEXT,expires INTEGER, op TEXT);
PRAGMA user_version=4;`

var clock = func() int64 { return time.Now().Unix() }
var checkpoint = func(string) {}

type changeRecord struct {
	Version    int      `json:"version"`
	Project    string   `json:"project"`
	Task       string   `json:"task"`
	Op         string   `json:"op"`
	Device     string   `json:"device"`
	Session    string   `json:"session"`
	Actor      string   `json:"actor"`
	Action     string   `json:"action"`
	At         int64    `json:"at"`
	Generation int64    `json:"generation"`
	Parents    []string `json:"parents"`
	Payload    string   `json:"payload"`
	Hash       string   `json:"hash"`
}

// The payload is an exact UTF-8 string. Verifiers never reserialize JSON.
// A byte length before each field prevents ambiguous concatenations.
func (r changeRecord) digest() string {
	var b bytes.Buffer
	fields := []string{"worktutor.history", strconv.Itoa(r.Version), r.Project, r.Task, r.Op, r.Device, r.Session, r.Actor, r.Action, strconv.FormatInt(r.At, 10), strconv.FormatInt(r.Generation, 10), strconv.Itoa(len(r.Parents))}
	fields = append(fields, r.Parents...)
	for _, field := range append(fields, r.Payload) {
		fmt.Fprintf(&b, "%d:%s", len(field), field)
	}
	return hash(b.String())
}

type content struct {
	State   *Task  `json:"state,omitempty"`
	Note    string `json:"note,omitempty"`
	Request string `json:"request,omitempty"`
	Lease   string `json:"lease,omitempty"`
	Base    int64  `json:"base,omitempty"`
	Legacy  int64  `json:"legacy,omitempty"`
}

func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
func mac(secret, data string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(data))
	return hex.EncodeToString(h.Sum(nil))
}

type request struct {
	Action  string `json:"action"`
	ID      string `json:"id"`
	Body    params `json:"body"`
	Op      string `json:"op"`
	Device  string `json:"device"`
	Session string `json:"session"`
	Proof   string `json:"proof"`
	Base    int64  `json:"base"`
}

func (q request) fingerprint() string {
	b := params{}
	for k, v := range q.Body {
		b[k] = v
	}
	return hash(encode([]any{q.Action, q.ID, b, q.Device, q.Session, q.Proof}))
}
func (q request) actor() string { v, _ := q.Body["agent"].(string); return v }

// Keep the raw installation evidence in local task and event rows. Convert
// only known WorkTutor executable references before the first journal hash.
// Other private text still fails the transfer check.
var installPath = regexp.MustCompile(`~/(?:\.local/bin/(?:worktutor|wt)(?:\.exe)?|\.worktutor/backups/(?:worktutor|wt)-[0-9]+\.[0-9]+\.[0-9]+)([.,;:!?)]?(?:\s|$))`)

func portableEvidence(text string) string {
	return installPath.ReplaceAllStringFunc(text, func(path string) string {
		match := installPath.FindStringSubmatch(path)
		label := "[local WorkTutor executable]"
		if strings.HasPrefix(path, "~/.worktutor/backups/") {
			label = "[local WorkTutor backup]"
		}
		return label + match[1]
	})
}
func (q request) event(project, id string, gen int64, action string, c content) changeRecord {
	if action == "legacy:submit" || action == "submit" {
		c.Note = portableEvidence(c.Note)
	}
	if c.State != nil {
		t := *c.State
		t.Evidence = portableEvidence(t.Evidence)
		c.State = &t
	}
	return changeRecord{Version: 1, Project: project, Task: id, Op: q.Op, Device: q.Device, Session: q.Session, Actor: q.actor(), Action: action, At: clock(), Generation: gen, Payload: encode(c)}
}
func makeRequest(db *sql.DB, action, id string, p params) (request, error) {
	var key string
	if err := db.QueryRow("SELECT secret FROM identity").Scan(&key); err != nil {
		return request{}, err
	}
	op := os.Getenv("WT_OP")
	if op == "" {
		op = randomID(16)
	}
	scope := "session:" + os.Getenv("WT_SESSION")
	if scope == "session:" {
		actor, _ := p["agent"].(string)
		scope = "actor:" + actor
	}
	session := mac(key, scope)
	return request{Action: action, ID: id, Body: p, Device: hash(key), Session: session, Op: mac(key, "op:"+op), Proof: mac(key, "retry:"+op)}, nil
}
func stringsFrom(q queryer, sql string, args ...any) ([]string, error) {
	rows, err := q.Query(sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err = rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
func heads(q queryer, project string) ([]string, error) {
	return stringsFrom(q, "SELECT hash FROM heads WHERE project=? ORDER BY hash", project)
}
func record(tx *sql.Tx, r changeRecord) (changeRecord, error) {
	var err error
	r.Parents, err = heads(tx, r.Project)
	if err != nil {
		return r, err
	}
	r.Hash = r.digest()
	return r, storeRecord(tx, r)
}
func storeRecord(tx *sql.Tx, r changeRecord) error {
	if err := r.check(); err != nil {
		return err
	}
	for _, parent := range r.Parents {
		var p string
		if tx.QueryRow("SELECT project FROM changes WHERE hash=?", parent).Scan(&p) != nil || p != r.Project {
			return errors.New("missing parent")
		}
		if _, err := tx.Exec("DELETE FROM heads WHERE project=? AND hash=?", p, parent); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT INTO changes VALUES(?,?,?,?)", r.Hash, r.Project, r.Op, encode(r)); err != nil {
		return err
	}
	_, err := tx.Exec("INSERT INTO heads VALUES(?,?)", r.Project, r.Hash)
	return err
}
func (r changeRecord) check() error {
	if r.Version != 1 || r.Hash != r.digest() || r.Op == "" || r.Device == "" || r.Session == "" || r.Actor == "" || r.Generation < 1 || r.Parents == nil || !slices.IsSorted(r.Parents) || !json.Valid([]byte(r.Payload)) {
		return errors.New("invalid history event")
	}
	for i, h := range r.Parents {
		if len(h) != 64 || i > 0 && r.Parents[i-1] == h {
			return errors.New("invalid parents")
		}
	}
	return nil
}
func loadRecords(q queryer, project string) ([]changeRecord, error) {
	rows, err := q.Query("SELECT hash,op,body FROM changes WHERE project=? ORDER BY rowid", project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []changeRecord{}
	for rows.Next() {
		var h, op, body string
		var r changeRecord
		if err = rows.Scan(&h, &op, &body); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(body), &r) != nil || r.Hash != h || r.Op != op || r.Project != project || r.check() != nil {
			return nil, errors.New("corrupt history")
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// Verify a whole graph before changing any projection. Use lexical ordering
// for independent branches. An identical message can arrive more than once.
func ordered(project string, records []changeRecord) ([]changeRecord, []string, error) {
	return sortEvents(project, records, nil)
}
func sortEvents(project string, records []changeRecord, anchors map[string]bool) ([]changeRecord, []string, error) {
	nodes := map[string]changeRecord{}
	ops := map[string]string{}
	children := map[string][]string{}
	degree := map[string]int{}
	for _, r := range records {
		if r.Project != project || r.check() != nil {
			return nil, nil, errors.New("invalid project or event digest")
		}
		if old := ops[r.Op]; old != "" && old != r.Hash {
			return nil, nil, errors.New("conflicting operation ID")
		}
		if _, ok := nodes[r.Hash]; ok {
			continue
		}
		nodes[r.Hash] = r
		ops[r.Op] = r.Hash
		degree[r.Hash] = len(r.Parents)
		for _, p := range r.Parents {
			if anchors[p] {
				degree[r.Hash]--
				continue
			}
			children[p] = append(children[p], r.Hash)
		}
	}
	ready := []string{}
	tips := []string{}
	for h := range nodes {
		if degree[h] == 0 {
			ready = append(ready, h)
		}
		if len(children[h]) == 0 {
			tips = append(tips, h)
		}
	}
	var out []changeRecord
	for len(ready) > 0 {
		slices.Sort(ready)
		h := ready[0]
		ready = ready[1:]
		out = append(out, nodes[h])
		for _, child := range children[h] {
			degree[child]--
			if degree[child] == 0 {
				ready = append(ready, child)
			}
		}
	}
	if len(out) != len(nodes) {
		return nil, nil, errors.New("missing parent or cycle")
	}
	slices.Sort(tips)
	return out, tips, nil
}

func snapshot(tx *sql.Tx, id string) (content, error) {
	t, err := get(tx, id)
	if err != nil {
		return content{}, err
	}
	c := content{State: &t}
	err = tx.QueryRow("SELECT state,assignee,expires,lease_op FROM tasks WHERE id=?", id).Scan(&t.Status, &t.Assignee, &t.Expires, &c.Lease)
	t.Claim = ""
	t.Children = nil
	t.BlockedBy = nil
	t.Blocks = nil
	return c, err
}
func migrateLedger(tx *sql.Tx) error {
	if _, err := tx.Exec(ledgerSchema); err != nil {
		return err
	}
	var key string
	if err := tx.QueryRow("SELECT secret FROM identity").Scan(&key); err != nil {
		return err
	}
	ids, err := stringsFrom(tx, "SELECT id FROM tasks ORDER BY rowid")
	if err != nil {
		return err
	}
	for _, id := range ids {
		c, err := snapshot(tx, id)
		if err != nil {
			return err
		}
		q := request{Device: hash(key), Session: hash("migration"), Body: params{"agent": "local"}}
		rows, e := tx.Query("SELECT id,at,actor,action,note FROM events WHERE task=? ORDER BY id", id)
		if e != nil {
			return e
		}
		var previous []changeRecord
		for rows.Next() {
			var seq, at int64
			var actor, a, n string
			if e = rows.Scan(&seq, &at, &actor, &a, &n); e != nil {
				rows.Close()
				return e
			}
			q.Op = mac(key, fmt.Sprint("legacy:", seq))
			r := q.event(c.State.Project, id, 1, "legacy:"+a, content{Legacy: seq, Note: n})
			r.At = at
			if actor != "" {
				r.Actor = actor
			}
			previous = append(previous, r)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		rows.Close()
		for _, r := range previous {
			if _, e = record(tx, r); e != nil {
				return e
			}
		}
		q.Op = mac(key, "initial:"+id)
		if _, e = record(tx, q.event(c.State.Project, id, 1, "initial", c)); e != nil {
			return e
		}
	}
	return nil
}

func audit(tx *sql.Tx, project string) ([]changeRecord, []string, error) {
	list, err := loadRecords(tx, project)
	if err != nil {
		return nil, nil, err
	}
	sorted, tips, err := ordered(project, list)
	if err != nil {
		return nil, nil, err
	}
	actual, err := heads(tx, project)
	if err != nil {
		return nil, nil, err
	}
	if !slices.Equal(tips, actual) {
		return nil, nil, errors.New("stored heads do not match the graph")
	}
	return sorted, tips, nil
}
