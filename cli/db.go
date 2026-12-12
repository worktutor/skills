package main

import (
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"
)

// Calculate readiness before filtering and pagination, including for old
// databases. Keep the on-disk view usable by ordinary SQLite clients.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("wt_prepared", 3, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		if prepared(args[0].(string), args[1].(string), args[2].(string)) {
			return int64(1), nil
		}
		return int64(0), nil
	})
}

type Task struct {
	LocalCopy   bool     `json:"local_copy,omitempty"`
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Project     string   `json:"project"`
	ProjectID   string   `json:"project_id,omitempty"`
	Priority    int      `json:"priority"`
	Labels      []string `json:"labels"`
	Due         string   `json:"due,omitempty"`
	DeferUntil  string   `json:"defer_until,omitempty"`
	Description string   `json:"description"`
	Limits      string   `json:"limits"`
	Check       string   `json:"check"`
	Status      string   `json:"status"`
	Evidence    string   `json:"evidence"`
	Assignee    string   `json:"assignee,omitempty"`
	Expires     int64    `json:"expires,omitempty"`
	Claim       string   `json:"claim,omitempty"`
	Parent      string   `json:"parent,omitempty"`
	LatestNote  string   `json:"latest_note,omitempty"`
	Children    []string `json:"children"`
	Blocks      []string `json:"blocks"`
	Depends     []string `json:"depends"`
	BlockedBy   []string `json:"blocked_by"`
	Created     int64    `json:"created"`
	Updated     int64    `json:"updated"`
}

const schema = `
CREATE TABLE tasks (
 id TEXT PRIMARY KEY, title TEXT NOT NULL CHECK(length(trim(title))>0),
 project TEXT NOT NULL, priority INTEGER NOT NULL CHECK(priority BETWEEN 0 AND 4),
 description TEXT NOT NULL, limits_text TEXT NOT NULL, check_text TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'open' CHECK(state IN ('open','review','closed')),
 evidence TEXT NOT NULL DEFAULT '', assignee TEXT NOT NULL DEFAULT '',
 claim_hash TEXT NOT NULL DEFAULT '', expires INTEGER NOT NULL DEFAULT 0,
 created INTEGER NOT NULL, updated INTEGER NOT NULL
);
CREATE INDEX queue ON tasks(state,priority,created);
CREATE INDEX by_project ON tasks(project,state);
CREATE TABLE deps (
 task TEXT NOT NULL REFERENCES tasks(id), prerequisite TEXT NOT NULL REFERENCES tasks(id),
 PRIMARY KEY(task,prerequisite), CHECK(task<>prerequisite)
);
CREATE TABLE events (
 id INTEGER PRIMARY KEY, task TEXT NOT NULL REFERENCES tasks(id), at INTEGER NOT NULL,
 action TEXT NOT NULL, actor TEXT NOT NULL, note TEXT NOT NULL
);
CREATE INDEX history ON events(task,id);
CREATE VIEW backlog AS
 SELECT t.*, t.rowid AS seq, CASE WHEN expires>unixepoch() THEN 'active'
   WHEN state='open' AND EXISTS (SELECT 1 FROM deps d JOIN tasks p ON p.id=d.prerequisite
         WHERE d.task=t.id AND p.state<>'closed') THEN 'blocked'
   ELSE state END AS status FROM tasks t;
PRAGMA user_version=1;`

// Older clients must refuse v2 rather than silently ignoring parent links.
const hierarchy = `
ALTER TABLE tasks ADD COLUMN parent TEXT REFERENCES tasks(id) CHECK (parent <> id);
CREATE INDEX by_parent ON tasks(parent);
CREATE INDEX by_prerequisite ON deps(prerequisite,task);
PRAGMA user_version=2;`

const schemaVersion = 3
const planning = `
ALTER TABLE tasks ADD COLUMN labels TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(labels));
ALTER TABLE tasks ADD COLUMN due TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN defer_until TEXT NOT NULL DEFAULT '';
PRAGMA user_version=3;`

// A Windows drive is part of the path. Never treat it as a URI host.
func dbURL(path string) url.URL {
	clean := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(clean, "/") {
		clean = "/" + clean
	}
	return url.URL{Scheme: "file", Path: clean}
}

func openDB() (*sql.DB, error) {
	dir, err := wtHome()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "tasks.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = file.Close(); err != nil {
		return nil, err
	}
	u := dbURL(path)
	db, err := sql.Open("sqlite", u.String()+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err = initDB(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func initDB(db *sql.DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == schemaVersion {
		return nil
	}
	// Recheck after obtaining the write lock. Another process may have just initialized it.
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		fallthrough
	case 1:
		if _, err = tx.Exec(hierarchy); err != nil {
			return err
		}
		fallthrough
	case 2:
		if _, err = tx.Exec(planning); err != nil {
			return err
		}
	case schemaVersion:
	default:
		return fmt.Errorf("unsupported database version %d", version)
	}
	return tx.Commit()
}

type queryer interface {
	Query(string, ...any) (*sql.Rows, error)
}

type filter struct {
	ID, Project, Search, Status, Parent, Under, Label string
	Overdue                                           bool
	Limit, Offset                                     int
}

func list(q queryer, f filter) ([]Task, error) {
	query := `SELECT id,title,project,priority,description,limits_text,check_text,queue_status,evidence,
 CASE WHEN status='active' THEN assignee ELSE '' END,
 CASE WHEN status='active' THEN expires ELSE 0 END,created,updated,
 coalesce(parent,''), labels,due,defer_until,
 coalesce((SELECT actor||': '||note FROM events WHERE task=b.id AND action='note' ORDER BY id DESC LIMIT 1),''),
 (SELECT json_group_array(id ORDER BY priority,created,rowid) FROM tasks WHERE parent=b.id),
 (SELECT json_group_array(task ORDER BY task) FROM deps WHERE prerequisite=b.id),
 (SELECT json_group_array(prerequisite ORDER BY prerequisite) FROM deps WHERE task=b.id),
 (SELECT json_group_array(prerequisite ORDER BY prerequisite) FROM deps JOIN tasks ON tasks.id=prerequisite WHERE task=b.id AND state<>'closed')
 FROM (SELECT backlog.*, CASE WHEN status IN ('open','blocked') AND defer_until>date('now') THEN 'deferred'
 WHEN status IN ('open','blocked')
 AND NOT wt_prepared(description, limits_text, check_text) THEN 'captured'
 ELSE status END AS queue_status FROM backlog) b WHERE 1`
	args := []any{}
	if f.ID != "" {
		query += " AND id=?"
		args = append(args, f.ID)
	}
	if f.Project != "" {
		query += " AND project=?"
		args = append(args, f.Project)
	}
	if f.Parent != "" {
		query += " AND parent=?"
		args = append(args, f.Parent)
	}
	// Apply the branch limit before priority, pagination and the atomic claim.
	if f.Under != "" {
		query += ` AND id IN (WITH RECURSIVE branch(id) AS (
 SELECT id FROM tasks WHERE parent=? UNION
 SELECT t.id FROM tasks t JOIN branch ON t.parent=branch.id
 ) SELECT id FROM branch)`
		args = append(args, f.Under)
	}
	if f.Search != "" {
		query += " AND instr(lower(title||' '||description||' '||project||' '||id),lower(?))>0"
		args = append(args, f.Search)
	}
	if f.Label != "" {
		query += " AND EXISTS(SELECT 1 FROM json_each(b.labels) WHERE value=?)"
		args = append(args, f.Label)
	}
	if f.Overdue {
		query += " AND state<>'closed' AND due<>'' AND due<date('now')"
	}
	switch f.Status {
	case "":
		query += " AND state<>'closed'"
	case "all":
	case "deferred", "captured", "open", "blocked", "review", "active", "closed":
		query += " AND queue_status=?"
		args = append(args, f.Status)
	default:
		return nil, fmt.Errorf("unknown status %q", f.Status)
	}
	query += " ORDER BY priority,created,seq LIMIT ? OFFSET ?"
	if f.Limit == 0 {
		f.Limit = -1
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		var deps, blocked, children, blocks, labels string
		if err = rows.Scan(&t.ID, &t.Title, &t.Project, &t.Priority, &t.Description, &t.Limits, &t.Check, &t.Status, &t.Evidence, &t.Assignee, &t.Expires, &t.Created, &t.Updated, &t.Parent, &labels, &t.Due, &t.DeferUntil, &t.LatestNote, &children, &blocks, &deps, &blocked); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(labels), &t.Labels); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(children), &t.Children); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(blocks), &t.Blocks); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(deps), &t.Depends); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(blocked), &t.BlockedBy); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func get(q queryer, id string) (Task, error) {
	if id == "" {
		return Task{}, errors.New("task ID required")
	}
	tasks, err := list(q, filter{ID: id, Status: "all"})
	if err != nil {
		return Task{}, err
	}
	if len(tasks) == 0 {
		return Task{}, fmt.Errorf("task %s not found", id)
	}
	return tasks[0], nil
}

func randomID(n int) string {
	data := make([]byte, n)
	rand.Read(data)
	return hex.EncodeToString(data)
}

func writeTask(db *sql.DB, actor, action, note string, change func(*sql.Tx) (string, error)) (Task, error) {
	tx, err := db.Begin()
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	id, err := change(tx)
	if err != nil {
		return Task{}, err
	}
	if _, err = tx.Exec("UPDATE tasks SET updated=unixepoch() WHERE id=?", id); err != nil {
		return Task{}, err
	}
	t, err := get(tx, id)
	if err != nil {
		return Task{}, err
	}
	// Preserve the terms a worker received, including after later corrections.
	if action == "add" || action == "update" || action == "claim" || action == "claim-next" {
		snapshot, e := json.Marshal(params{"title": t.Title, "project": t.Project, "description": t.Description, "limits": t.Limits, "check": t.Check, "depends": t.Depends, "parent": t.Parent, "labels": t.Labels, "due": t.Due, "defer_until": t.DeferUntil})
		if e != nil {
			return Task{}, e
		}
		note = string(snapshot)
	}
	if _, err = tx.Exec("INSERT INTO events(task,at,action,actor,note) VALUES(?,unixepoch(),?,?,?)", id, action, actor, note); err != nil {
		return Task{}, err
	}
	if action == "note" {
		t.LatestNote = actor + ": " + note
	}
	return t, tx.Commit()
}

func add(db *sql.DB, actor string, t Task) (Task, error) {
	return writeTask(db, actor, "add", "", func(tx *sql.Tx) (string, error) {
		id := "wt-" + randomID(5)
		if t.Parent != "" {
			project, err := parentProject(tx, id, t.Parent)
			if err != nil {
				return "", err
			}
			if t.Project != "" && t.Project != project {
				return "", errParentProject
			}
			t.Project = project
		}
		if t.Labels == nil {
			t.Labels = []string{}
		}
		labels, err := json.Marshal(t.Labels)
		if err != nil {
			return "", err
		}
		_, err = tx.Exec(`INSERT INTO tasks(id,title,project,priority,description,limits_text,check_text,parent,labels,due,created,updated)
 VALUES(?,?,?,?,?,?,?,nullif(?,''),?,?,unixepoch(),unixepoch())`, id, t.Title, t.Project, t.Priority, t.Description, t.Limits, t.Check, t.Parent, string(labels), t.Due)
		return id, err
	})
}

var errParentProject = errors.New("keep a task and its parent in one project. Use a dependency across projects")

// Run under the same immediate write lock as the edit. Two simultaneous
// moves cannot each make the other task their parent.
func parentProject(tx *sql.Tx, id, parent string) (string, error) {
	var project string
	var cycle bool
	err := tx.QueryRow(`WITH RECURSIVE ancestors(id,parent) AS (
 SELECT id,parent FROM tasks WHERE id=? UNION
 SELECT t.id,t.parent FROM tasks t JOIN ancestors a ON t.id=a.parent
 ) SELECT project, EXISTS(SELECT 1 FROM ancestors WHERE id=?) FROM tasks WHERE id=?`, parent, id, parent).Scan(&project, &cycle)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("parent %s not found", parent)
	}
	if err != nil {
		return "", err
	}
	if cycle {
		return "", errors.New("parent cycle")
	}
	return project, nil
}
