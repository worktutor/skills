package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type Policy struct {
	Authority string `toml:"authority" json:"authority"`
	Seconds   int    `toml:"seconds" json:"seconds"`
	Maximum   int    `toml:"maximum" json:"maximum"`
	Renewal   string `toml:"renewal" json:"renewal"`
	Takeover  string `toml:"takeover" json:"takeover"`
	Late      string `toml:"late" json:"late"`
	Conflict  string `toml:"conflict" json:"conflict"`
	Acceptor  string `toml:"acceptor" json:"acceptor"`
}

func defaults() Policy { return Policy{"local", 1800, 86400, "allow", "safe", "keep", "review", ""} }
func (p Policy) validate() error {
	if (p.Authority != "local" && p.Authority != "site") || p.Seconds < 1 || p.Seconds > p.Maximum || p.Maximum > 86400 ||
		(p.Renewal != "allow" && p.Renewal != "deny") || (p.Takeover != "safe" && p.Takeover != "review") ||
		(p.Late != "keep" && p.Late != "reject") || p.Conflict != "review" || len(p.Acceptor) > 100 {
		return errors.New("invalid policy.toml")
	}
	return nil
}
func policyFor(project string) (Policy, error) {
	dir, e := wtHome()
	if e != nil {
		return Policy{}, e
	}
	b, e := os.ReadFile(filepath.Join(dir, "policy.toml"))
	if os.IsNotExist(e) {
		return defaults(), nil
	}
	if e != nil {
		return Policy{}, e
	}
	file := struct {
		Default Policy                    `toml:"default"`
		Project map[string]map[string]any `toml:"project"`
	}{Default: defaults()}
	if e = toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&file); e != nil {
		return Policy{}, errors.New("check policy.toml")
	}
	p := file.Default
	if part, ok := file.Project[project]; ok {
		raw, err := toml.Marshal(part)
		if err != nil {
			return p, err
		}
		if err = toml.NewDecoder(bytes.NewReader(raw)).DisallowUnknownFields().Decode(&p); err != nil {
			return p, errors.New("invalid project policy")
		}
	}
	return p, p.validate()
}

func (p Policy) owner(actor string) error {
	if p.Acceptor != "" && p.Acceptor != actor {
		return errors.New("only the configured acceptor can decide")
	}
	return nil
}
func (p Policy) ttl(body params) (int, error) {
	n, ok := body["ttl"].(int)
	if body["default_ttl"] == true || !ok {
		n = p.Seconds
	}
	if n < 1 || n > p.Maximum {
		return 0, fmt.Errorf("claim must last 1 to %d seconds", p.Maximum)
	}
	return n, nil
}

func guard(tx *sql.Tx, id string) error {
	_, err := tx.Exec(`INSERT OR REPLACE INTO guards SELECT id,revision,generation,number,session,expires,lease_op FROM tasks WHERE id=?`, id)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR IGNORE INTO grants SELECT claim_hash,id,session FROM tasks WHERE id=? AND claim_hash<>''", id)
	return err
}
func validLease(tx *sql.Tx, q request, id string) bool {
	token, _ := q.Body["claim"].(string)
	if token == "" {
		return false
	}
	var ok bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM tasks t LEFT JOIN guards g ON g.id=t.id WHERE t.id=? AND t.expires>? AND t.claim_hash=? AND t.state='open' AND
 ((t.lease_op='' AND t.session='' AND t.number=0 AND t.generation=1) OR
 (t.revision=g.revision AND t.generation=g.generation AND t.number=g.number
 AND t.session=g.session AND t.session=? AND t.expires=g.expires AND t.lease_op=g.op)))`, id, clock(), hash(token), q.Session).Scan(&ok)
	return err == nil && ok
}

var errStale = errors.New("invalid or expired claim")
var errSavedLate = errors.New("stale claim. Evidence saved for review only")

func reserve(tx *sql.Tx, t Task, q request, policy Policy, key string) (string, error) {
	if t.Status == "captured" {
		return "", errors.New("task is captured. Use worktutor prepare before claiming it")
	}
	if t.Status != "open" {
		return "", fmt.Errorf("task is %s", t.Status)
	}
	var old string
	if err := tx.QueryRow("SELECT claim_hash FROM tasks WHERE id=?", t.ID).Scan(&old); err != nil {
		return "", err
	}
	if t.Effect || (policy.Takeover == "review" && old != "") {
		return "", errors.New("check previous work first. Ask the acceptor to clear-effects with a reason")
	}
	ttl, err := policy.ttl(q.Body)
	if err != nil {
		return "", err
	}
	token := mac(key, "claim:"+q.Op)
	_, err = tx.Exec("UPDATE tasks SET assignee=?,claim_hash=?,expires=?,number=number+1,session=?,lease_op=? WHERE id=?", q.actor(), hash(token), clock()+int64(ttl), q.Session, q.Op, t.ID)
	return t.ID, err
}
func useLease(tx *sql.Tx, t Task, q request, p Policy) (string, error) {
	if !validLease(tx, q, t.ID) {
		return "", errStale
	}
	var err error
	switch q.Action {
	case "verify":
		return t.ID, nil
	case "effects":
		_, err = tx.Exec("UPDATE tasks SET effect=1 WHERE id=?", t.ID)
	case "renew":
		if p.Renewal == "deny" {
			return "", errors.New("renewal disabled")
		}
		ttl, e := p.ttl(q.Body)
		if e != nil {
			return "", e
		}
		_, err = tx.Exec("UPDATE tasks SET expires=? WHERE id=?", clock()+int64(ttl), t.ID)
		if err == nil {
			err = guard(tx, t.ID)
		}
	case "release", "submit":
		if q.Action == "release" && t.Effect {
			return "", errors.New("check external effects before release")
		}
		if q.Action == "submit" {
			text, _ := q.Body["evidence"].(string)
			if strings.TrimSpace(text) == "" {
				return "", errors.New("supply evidence")
			}
			if _, err = tx.Exec("UPDATE tasks SET state='review',evidence=?,effect=0 WHERE id=?", text, t.ID); err != nil {
				return "", err
			}
		}
		_, err = tx.Exec("UPDATE tasks SET assignee='',expires=0,session='',claim_hash='',lease_op='' WHERE id=?", t.ID)
	default:
		return "", errors.New("bad lease operation")
	}
	return t.ID, err
}

func saveLate(tx *sql.Tx, q request, p Policy) error {
	if p.Late != "keep" {
		return errStale
	}
	token, _ := q.Body["claim"].(string)
	note, _ := q.Body["evidence"].(string)
	var ok int
	if note == "" || tx.QueryRow("SELECT 1 FROM grants WHERE digest=? AND task=? AND session=?", hash(token), q.ID, q.Session).Scan(&ok) != nil {
		return errStale
	}
	t, e := get(tx, q.ID)
	if e != nil {
		return e
	}
	r := q.event(t.Project, q.ID, t.Generation, "late", content{Note: note, Request: q.fingerprint()})
	if _, e = tx.Exec("INSERT INTO events(task,at,action,actor,note) VALUES(?,?,?,?,?)", q.ID, r.At, "late", q.actor(), note); e != nil {
		return e
	}
	if _, e = record(tx, r); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	return errSavedLate
}
