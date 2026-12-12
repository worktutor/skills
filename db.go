package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type Task struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Project     string   `json:"project"`
	Priority    int      `json:"priority"`
	Description string   `json:"description"`
	Limits      string   `json:"limits"`
	Check       string   `json:"check"`
	Status      string   `json:"status"`
	Evidence    string   `json:"evidence"`
	Assignee    string   `json:"assignee,omitempty"`
	Expires     int64    `json:"expires,omitempty"`
	Claim       string   `json:"claim,omitempty"`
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

func openDB() (*sql.DB, error) {
	dir := os.Getenv("WT_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(home, ".worktutor")
	}
	if !filepath.IsAbs(dir) {
		return nil, errors.New("WT_HOME must be an absolute directory")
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
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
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
	if version == 1 {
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
	case 1:
	default:
		return fmt.Errorf("unsupported database version %d", version)
	}
	return tx.Commit()
}

type queryer interface {
	Query(string, ...any) (*sql.Rows, error)
}

type filter struct {
	ID, Project, Search, Status string
	Limit, Offset               int
}

func list(q queryer, f filter) ([]Task, error) {
	query := `SELECT id,title,project,priority,description,limits_text,check_text,status,evidence,
 CASE WHEN status='active' THEN assignee ELSE '' END,
 CASE WHEN status='active' THEN expires ELSE 0 END,created,updated,
 (SELECT json_group_array(prerequisite ORDER BY prerequisite) FROM deps WHERE task=b.id),
 (SELECT json_group_array(prerequisite ORDER BY prerequisite) FROM deps JOIN tasks ON tasks.id=prerequisite WHERE task=b.id AND state<>'closed')
 FROM backlog b WHERE 1`
	args := []any{}
	if f.ID != "" {
		query += " AND id=?"
		args = append(args, f.ID)
	}
	if f.Project != "" {
		query += " AND project=?"
		args = append(args, f.Project)
	}
	if f.Search != "" {
		query += " AND instr(lower(title||' '||description||' '||project||' '||id),lower(?))>0"
		args = append(args, f.Search)
	}
	switch f.Status {
	case "":
		query += " AND state<>'closed'"
	case "all":
	case "open", "blocked", "review", "active", "closed":
		query += " AND status=?"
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
		var deps, blocked string
		if err = rows.Scan(&t.ID, &t.Title, &t.Project, &t.Priority, &t.Description, &t.Limits, &t.Check, &t.Status, &t.Evidence, &t.Assignee, &t.Expires, &t.Created, &t.Updated, &deps, &blocked); err != nil {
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
	if _, err = tx.Exec("INSERT INTO events(task,at,action,actor,note) VALUES(?,unixepoch(),?,?,?)", id, action, actor, note); err != nil {
		return Task{}, err
	}
	t, err := get(tx, id)
	if err != nil {
		return Task{}, err
	}
	return t, tx.Commit()
}

func add(db *sql.DB, actor string, t Task) (Task, error) {
	return writeTask(db, actor, "add", "", func(tx *sql.Tx) (string, error) {
		id := "wt-" + randomID(5)
		_, err := tx.Exec(`INSERT INTO tasks(id,title,project,priority,description,limits_text,check_text,created,updated)
 VALUES(?,?,?,?,?,?,?,unixepoch(),unixepoch())`, id, t.Title, t.Project, t.Priority, t.Description, t.Limits, t.Check)
		return id, err
	})
}
