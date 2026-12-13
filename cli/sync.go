package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/pflag"
)

const syncHelp = `worktutor sync [on|off|status] [--json]
  worktutor sync [--project NAME]  Exchange queued changes for a connected project.

  status [--project NAME]   Check the project and mirror on this computer
  on       Send every local task to your saved login, including finished
           tasks, the latest note and evidence. Send changes after each local edit.
  off      Stop sending changes. Existing copies stay on the website.
  worktutor sync  Send pending changes if sync is on.

The read-only mirror is off by default. Use worktutor login before worktutor sync on.`

func syncEnabled() (bool, error) {
	home, err := wtHome()
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var cfg struct {
		Sync bool `toml:"sync"`
	}
	err = toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(&cfg)
	if err != nil {
		return false, errors.New("check config.toml. Set sync = false or sync = true")
	}
	return cfg.Sync, nil
}

func setSync(enabled bool) error {
	home, err := wtHome()
	if err != nil {
		return err
	}
	path := filepath.Join(home, "config.toml")
	if _, err = syncEnabled(); err != nil {
		return err
	}
	if _, err = os.Lstat(path); err == nil {
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = fmt.Fprintf(file, "# Send all local tasks, the latest note and evidence to My work.\nsync = %t\n", enabled)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

type syncReport struct {
	Label   string `json:"status"`
	Enabled bool   `json:"enabled"`
	Pending int    `json:"pending"`
	Sent    int    `json:"sent"`
	Site    string `json:"site,omitempty"`
}

func (c connection) destination() string { return hash(c.Origin + "\n" + c.Token) }

// A status check must work offline and must never create a database.
func syncStatus(db *sql.DB) syncReport {
	on, err := syncEnabled()
	result := syncReport{Enabled: on, Label: "Sync off"}
	if err != nil {
		result.Label = "Check config.toml"
		return result
	}
	if !on {
		return result
	}
	result.Label = "Sync paused"
	c, err := readConnection()
	if err != nil {
		return result
	}
	result.Site = c.Origin
	if db != nil {
		var cursor int64
		var target string
		var exists bool
		if db.QueryRow("SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name='sync_state')").Scan(&exists) != nil {
			return result
		}
		if exists {
			if db.QueryRow("SELECT target,cursor FROM sync_state WHERE id=1").Scan(&target, &cursor) != nil || target != c.destination() {
				return result
			}
		}
		if db.QueryRow("SELECT COUNT(DISTINCT task) FROM events WHERE id>? AND task NOT IN (SELECT id FROM tasks JOIN authority USING(project))", cursor).Scan(&result.Pending) != nil {
			return result
		}
	}
	result.Label = "Sync on"
	if result.Pending > 0 {
		result.Label = fmt.Sprintf("Sync pending · %d", result.Pending)
	}
	return result
}

func syncCommand(args []string) error {
	flags := pflag.NewFlagSet("sync", pflag.ContinueOnError)
	asJSON := flags.Bool("json", false, "show JSON")
	project := flags.String("project", "", "connected project")
	help := flags.BoolP("help", "h", false, "show help")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *help {
		fmt.Println(syncHelp)
		return nil
	}
	op := flags.Arg(0)
	if flags.NArg() > 1 {
		return errors.New(syncHelp)
	}
	if flags.Changed("project") && ((op != "" && op != "status") || *project == "") {
		return errors.New("use --project NAME only with sync or sync status")
	}
	if op == "" {
		if ok, e := syncConnected(*project, *asJSON); ok || e != nil {
			return e
		}
	}
	var db *sql.DB
	var err error
	var sent int
	switch op {
	case "off":
		err = setSync(false)
	case "status":
		db, err = primeDB()
	case "on", "":
		enabled, e := syncEnabled()
		if e != nil {
			return e
		}
		if enabled || op == "on" {
			c, e := readConnection()
			if e != nil {
				return e
			}
			db, err = openDB()
			if err == nil {
				sent, err = pushLocal(db, c, op == "on", false)
				if active, _ := syncEnabled(); err != nil && active {
					err = fmt.Errorf("sync is on. Upload incomplete. Use worktutor sync to retry or worktutor sync off to stop. %w", err)
				}
			}
		}
	default:
		return errors.New(syncHelp)
	}
	if db != nil {
		defer db.Close()
	}
	if err != nil {
		return err
	}
	report := syncStatus(db)
	report.Sent = sent
	if op == "status" && (db != nil || *project != "") {
		if ok, e := projectStatus(db, *project, report, *asJSON); ok || e != nil {
			return e
		}
	}
	if *asJSON {
		return output(report)
	}
	fmt.Println(report.Label)
	if report.Site != "" {
		fmt.Println("My work:", report.Site+"/my-work")
	}
	if sent > 0 {
		fmt.Printf("Sent %d tasks. Update them on this computer.\n", sent)
	}
	if report.Label == "Sync paused" {
		fmt.Println("Check your login. Use worktutor sync on to approve this connection.")
	}
	if report.Pending > 0 {
		fmt.Println("Run worktutor sync to try again.")
	}
	if op == "off" {
		fmt.Println("Existing copies stay on the website.")
	}
	return nil
}

// Local writes have already committed. A failed upload must not invite
// a second local add, claim or submission.
func autoSync(db *sql.DB) {
	enabled, err := syncEnabled()
	if enabled {
		var c connection
		c, err = readConnection()
		if err == nil {
			_, err = pushLocal(db, c, false, true)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Saved locally. Sync incomplete.", err, "Run worktutor sync status.")
	}
}

type syncState struct {
	source, target string
	cursor         int64
}

// Give each SQLite database a stable source ID. Pin automatic sends to
// a saved login. A different login needs a new explicit approval.
func startSync(db *sql.DB, c connection, approve bool) (syncState, error) {
	var state syncState
	tx, err := db.Begin()
	if err != nil {
		return state, err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`CREATE TABLE IF NOT EXISTS sync_state (
 id INTEGER PRIMARY KEY CHECK(id=1), source TEXT NOT NULL, target TEXT NOT NULL, cursor INTEGER NOT NULL)`); err != nil {
		return state, err
	}
	if _, err = tx.Exec("INSERT OR IGNORE INTO sync_state VALUES(1,?,?,0)", uuid.NewString(), c.destination()); err != nil {
		return state, err
	}
	if approve {
		if _, err = tx.Exec("UPDATE sync_state SET target=?,cursor=0 WHERE target<>?", c.destination(), c.destination()); err != nil {
			return state, err
		}
	}
	if err = tx.QueryRow("SELECT source,target,cursor FROM sync_state").Scan(&state.source, &state.target, &state.cursor); err != nil {
		return state, err
	}
	if state.target != c.destination() {
		return state, errors.New("login changed. Check the account before you run worktutor sync on")
	}
	return state, tx.Commit()
}

// Only send the visible fields. Exclude credentials, claim secrets,
// folder bindings and the event history.
func copyFields(t Task, revision int64) params {
	state := t.Status
	if state != "closed" && state != "review" {
		state = "open"
	}
	return params{"key": t.ID, "revision": revision, "title": t.Title, "project": t.Project,
		"priority": t.Priority, "description": t.Description, "limits": t.Limits, "check": t.Check,
		"state": state, "evidence": portableEvidence(t.Evidence), "latest_note": t.LatestNote, "parent": t.Parent,
		"labels": t.Labels, "due": t.Due, "defer_until": t.DeferUntil, "depends": t.Depends,
		"assignee": t.Assignee, "expires": t.Expires}
}

// Read one consistent snapshot. Release the SQLite lock before HTTP.
func copyBatch(db *sql.DB, after int64) ([]params, int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, after, err
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT task,max(id) AS revision FROM events WHERE id>? AND task NOT IN (SELECT id FROM tasks JOIN authority USING(project)) GROUP BY task ORDER BY revision LIMIT 25", after)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()
	type change struct {
		key      string
		revision int64
	}
	var changes []change
	for rows.Next() {
		var item change
		if err = rows.Scan(&item.key, &item.revision); err != nil {
			return nil, after, err
		}
		changes = append(changes, item)
	}
	if err = rows.Err(); err != nil {
		return nil, after, err
	}
	var batch []params
	for _, change := range changes {
		task, e := get(tx, change.key)
		if e != nil {
			return nil, after, e
		}
		batch = append(batch, copyFields(task, change.revision))
		after = change.revision
	}
	return batch, after, tx.Commit()
}

func pushLocal(db *sql.DB, c connection, approve, automatic bool) (int, error) {
	server, err := newRemote(c.Origin, c.Token)
	if err != nil {
		return 0, err
	}
	state, err := startSync(db, c, approve)
	if err != nil {
		return 0, err
	}
	if approve {
		if err = setSync(true); err != nil {
			return 0, err
		}
	}
	if automatic {
		server.client.Timeout = 3 * time.Second
	}
	var high int64
	if err = db.QueryRow("SELECT coalesce(max(id),0) FROM events WHERE task NOT IN (SELECT id FROM tasks JOIN authority USING(project))").Scan(&high); err != nil {
		return 0, err
	}
	sent := 0
	for state.cursor < high {
		batch, next, err := copyBatch(db, state.cursor)
		if err != nil {
			return sent, err
		}
		if len(batch) == 0 {
			return sent, nil
		} // A project transferred during this send.
		enabled, err := syncEnabled()
		if err != nil || !enabled {
			return sent, err
		}
		saved, err := readConnection()
		if err != nil || saved != c {
			return sent, errors.New("connection changed during sync")
		}
		var ack struct {
			Source string
			Cursor int64
		}
		if err = server.request("POST", "/sync", params{"source": state.source, "rows": batch}, &ack); err != nil {
			return sent, err
		}
		if ack.Source != state.source || ack.Cursor != next {
			return sent, errors.New("website did not confirm this batch")
		}
		if _, err = db.Exec("UPDATE sync_state SET cursor=max(cursor,?) WHERE target=? AND source=?", next, state.target, state.source); err != nil {
			return sent, err
		}
		state.cursor = next
		sent += len(batch)
		if automatic && next < high {
			return sent, errors.New("more changes are waiting. Run worktutor sync")
		}
	}
	return sent, nil
}

// A plain sync inside a connected folder never enables the global mirror.
func syncProject(ref string) (string, error) {
	path, e := projectFile()
	if e != nil {
		return "", e
	}
	c, e := readCatalog(path)
	if e != nil {
		return "", e
	}
	if ref != "" {
		return c.key(ref), nil
	}
	ctx, e := c.resolve("", "local")
	if e != nil || ctx.Project == nil {
		return "", e
	}
	return ctx.Project.ID, nil
}

func projectStatus(db *sql.DB, ref string, mirror syncReport, asJSON bool) (bool, error) {
	project, e := syncProject(ref)
	if e != nil || project == "" {
		return false, e
	}
	var mode, head string
	var cursor, pending int64
	e = sql.ErrNoRows
	if db != nil {
		e = db.QueryRow(`SELECT a.mode, COALESCE(c.cursor,0), COALESCE(c.head,''),
			(SELECT COUNT(*) FROM pending JOIN changes USING(hash) WHERE changes.project=a.project)
			FROM authority a LEFT JOIN checkpoints c USING(project) WHERE a.project=?`,
			project).Scan(&mode, &cursor, &head, &pending)
	}
	if errors.Is(e, sql.ErrNoRows) {
		if ref == "" {
			return false, nil
		}
		mode = "unconnected"
	} else if e != nil {
		return false, e
	}
	if asJSON {
		return true, output(params{"status": "Project snapshot", "project": project, "authority": mode,
			"cursor": cursor, "head": head, "pending": pending, "enabled": mirror.Enabled, "mirror": mirror})
	}
	fmt.Println("Claim authority:", mode)
	if head != "" {
		fmt.Println("Last confirmed change:", cursor)
	}
	fmt.Println("Queued locally:", pending)
	fmt.Println("Read-only mirror:", mirror.Label)
	return true, nil
}

func syncConnected(ref string, asJSON bool) (bool, error) {
	project, e := syncProject(ref)
	if e != nil || project == "" {
		return false, e
	}
	if ref == "" {
		db, e := primeDB()
		if e != nil {
			return false, e
		}
		if db == nil {
			return false, nil
		}
		var connected bool
		e = db.QueryRow("SELECT EXISTS(SELECT 1 FROM authority WHERE project=?)", project).Scan(&connected)
		db.Close()
		if e != nil || !connected {
			return false, e
		}
	}
	db, e := openDB()
	if e != nil {
		return false, e
	}
	defer db.Close()
	var mode string
	if db.QueryRow("SELECT mode FROM authority WHERE project=?", project).Scan(&mode) != nil || mode != "site" {
		return true, errors.New("use connect or join first, or finish the pending transfer")
	}
	var before, after int64
	if err := db.QueryRow("SELECT cursor FROM checkpoints WHERE project=?", project).Scan(&before); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return true, err
	}
	if e = exchange(db, "reconcile", project, nil); e != nil {
		return true, e
	}
	var tip string
	if e = db.QueryRow("SELECT cursor,head FROM checkpoints WHERE project=?", project).Scan(&after, &tip); e != nil {
		return true, e
	}
	if asJSON {
		return true, output(params{"project": project, "cursor": after, "head": tip, "changes": after - before})
	}
	fmt.Printf("Synced %s. %d new changes.\n", project, after-before)
	return true, nil
}
