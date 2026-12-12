package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type backend interface {
	List(filter) ([]Task, error)
	Show(string) (Task, error)
	Change(string, string, params) (Task, error)
	History(string, int) ([]event, error)
}

type params map[string]any
type local struct{ *sql.DB }

func (s local) List(f filter) ([]Task, error) { return list(s.DB, f) }
func (s local) Show(id string) (Task, error)  { return get(s.DB, id) }

func hash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func (s local) Change(action, id string, p params) (Task, error) {
	actor := p["agent"].(string)
	str := func(k string) string { v, _ := p[k].(string); return v }
	if action == "add" {
		labels, _ := p["labels"].([]string)
		return add(s.DB, actor, Task{Labels: labels, Due: str("due"), Title: str("title"), Parent: str("parent"), Project: str("project"), Priority: p["priority"].(int), Description: str("description"), Limits: str("limits"), Check: str("check")})
	}
	token := ""
	note := str("evidence") + str("prerequisite") + str("reason") + str("note")
	result, err := writeTask(s.DB, actor, action, note, func(tx *sql.Tx) (string, error) {
		if action == "claim-next" {
			tasks, e := list(tx, filter{Status: "open", Project: str("project"), Search: str("search"), Under: str("under"), Label: str("label"), Limit: 1})
			if e != nil {
				return "", e
			}
			if len(tasks) == 0 {
				return "", errors.New("no ready tasks")
			}
			id = tasks[0].ID
		}
		task, e := get(tx, id)
		if e != nil {
			return "", e
		}
		exec := func(sql string, args ...any) (string, error) {
			_, e := tx.Exec(sql, args...)
			return id, e
		}
		switch action {
		case "note":
			if strings.TrimSpace(str("note")) == "" {
				return "", errors.New("supply a note")
			}
			return id, nil
		case "claim", "claim-next":
			if task.Status == "captured" {
				return "", errors.New("task is captured. Use worktutor prepare before claiming it")
			}
			if task.Status != "open" {
				return "", fmt.Errorf("task is %s", task.Status)
			}
			token = randomID(24)
			return exec("UPDATE tasks SET assignee=?,claim_hash=?,expires=unixepoch()+? WHERE id=?", actor, hash(token), p["ttl"], id)
		case "renew", "release", "submit":
			if str("claim") == "" {
				return "", errors.New("set WT_CLAIM to the token from the claim")
			}
			query := "UPDATE tasks SET assignee='',claim_hash='',expires=0"
			var args []any
			if action == "submit" {
				query += ",state='review',evidence=?"
				args = append(args, str("evidence"))
			}
			if action == "renew" {
				query = "UPDATE tasks SET expires=unixepoch()+?"
				args = append(args, p["ttl"])
			}
			res, e := tx.Exec(query+" WHERE id=? AND expires>unixepoch() AND claim_hash=?", append(args, id, hash(str("claim")))...)
			if e != nil {
				return "", e
			}
			if n, e := res.RowsAffected(); e != nil || n != 1 {
				return "", errors.New("invalid or expired claim")
			}
			return id, nil
		case "close":
			if task.Status == "captured" && len(task.Blocks) > 0 {
				return "", errors.New("a dismissal cannot satisfy a dependency. Prepare the order or remove the dependency")
			}
			if task.Status != "review" && !(task.Status == "captured" && len(task.BlockedBy) == 0) {
				return "", fmt.Errorf("task is %s", task.Status)
			}
			return exec("UPDATE tasks SET state='closed',assignee='',expires=0,claim_hash='' WHERE id=?", id)
		case "reopen":
			if task.Status != "closed" && task.Status != "review" {
				return "", fmt.Errorf("task is %s", task.Status)
			}
			var count int
			if e := tx.QueryRow(`SELECT count(*) FROM deps JOIN backlog ON task=id WHERE prerequisite=? AND status IN ('active','review','closed')`, id).Scan(&count); e != nil {
				return "", e
			}
			if count > 0 {
				return "", errors.New("reopen dependent tasks first")
			}
			return exec("UPDATE tasks SET state='open',evidence='' WHERE id=?", id)
		}
		if task.Status != "deferred" && task.Status != "captured" && task.Status != "open" && task.Status != "blocked" {
			return "", fmt.Errorf("task is %s", task.Status)
		}
		switch action {
		case "update":
			project, move := p["project"].(string)
			if !move {
				project = task.Project
			}
			if project != task.Project && len(task.Children) > 0 {
				return "", errParentProject
			}
			parent, changeParent := p["parent"].(string)
			if !changeParent {
				parent = task.Parent
			}
			if parent != "" && (move || changeParent) {
				key, err := parentProject(tx, id, parent)
				if err != nil {
					return "", err
				}
				if key != project {
					return "", errParentProject
				}
			}
			var sets []string
			var args []any
			if values, ok := p["labels"].([]string); ok {
				labels, err := json.Marshal(values)
				if err != nil {
					return "", err
				}
				sets = append(sets, "labels=?")
				args = append(args, string(labels))
			}
			if changeParent {
				sets = append(sets, "parent=nullif(?,'')")
				args = append(args, parent)
			}
			for key, col := range map[string]string{"due": "due", "defer_until": "defer_until", "title": "title", "priority": "priority", "project": "project", "description": "description", "limits": "limits_text", "check": "check_text"} {
				if value, ok := p[key]; ok {
					sets = append(sets, col+"=?")
					args = append(args, value)
				}
			}
			if len(sets) == 0 {
				return "", errors.New("no changes specified")
			}
			return exec("UPDATE tasks SET "+strings.Join(sets, ",")+" WHERE id=?", append(args, id)...)
		case "depend", "undepend":
			pre := str("prerequisite")
			if required, e := get(tx, pre); e != nil {
				return "", e
			} else if action == "depend" && required.Status == "closed" && required.Evidence == "" {
				return "", errors.New("a dismissed request cannot satisfy a dependency")
			}
			if action == "undepend" {
				return exec("DELETE FROM deps WHERE task=? AND prerequisite=?", id, pre)
			}
			var cycle bool
			if e := tx.QueryRow(`WITH RECURSIVE chain(id) AS (SELECT ? UNION SELECT prerequisite FROM deps JOIN chain ON task=chain.id)
    SELECT EXISTS(SELECT 1 FROM chain WHERE id=?)`, pre, id).Scan(&cycle); e != nil {
				return "", e
			}
			if cycle {
				return "", errors.New("dependency cycle")
			}
			return exec("INSERT INTO deps(task,prerequisite) VALUES(?,?) ON CONFLICT DO NOTHING", id, pre)
		}
		return "", errors.New("unknown action")
	})
	if err == nil {
		result.Claim = token
	}
	return result, err
}

type event struct {
	ID     string `json:"id"`
	At     int64  `json:"at"`
	Action string `json:"action"`
	Actor  string `json:"actor"`
	Note   string `json:"note"`
}

func (s local) History(id string, limit int) ([]event, error) {
	rows, err := s.Query("SELECT task,at,action,actor,note FROM events WHERE ?='' OR task=? ORDER BY id DESC LIMIT ?", id, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []event{}
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.ID, &e.At, &e.Action, &e.Actor, &e.Note); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
