package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestDigestVector(t *testing.T) {
	r := changeRecord{1, "demo", "wt-0000000001", "op", "device", "session", "Sam", "note", 1700000000, 1, []string{strings.Repeat("a", 64), strings.Repeat("b", 64)}, `{"note":"Café 📝"}`, ""}
	if r.digest() != "7be7929d5ffb9d614ee4b8537c1295297e22c30e61e53c058c7e2f2b8b9e258d" {
		t.Fatal("digest differs from the Elixir vector")
	}
}

func mustOK(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func TestPrivateInstallationEvidence(t *testing.T) {
	original := "Installed ~/.local/bin/wt. Backup ~/.worktutor/backups/wt-1.2.3."
	if portableEvidence(original) != "Installed [local WorkTutor executable]. Backup [local WorkTutor backup]." {
		t.Fatal("paths in submission")
	}
	for _, raw := range []string{"~/.local/bin/wt/config", "~/private/name", "~/.worktutor/backups/wt-1.2.3.token"} {
		if portableEvidence(raw) != raw || !privateText.MatchString(raw) {
			t.Fatal("private path must still block transfer")
		}
	}
	dir := t.TempDir()
	t.Setenv("WT_HOME", dir)
	s := testDB(t)
	item, e := add(s.DB, "Sam", readyTask("Install"))
	mustOK(t, e)
	grant, e := s.Change("claim", item.ID, params{"agent": "Sam"})
	mustOK(t, e)
	_, e = s.Change("submit", item.ID, params{"agent": "Sam", "claim": grant.Claim, "evidence": original})
	mustOK(t, e)
	tx, e := s.Begin()
	mustOK(t, e)
	defer tx.Rollback()
	records, _, e := audit(tx, item.Project)
	mustOK(t, e)
	if strings.Contains(encode(records), "~/") {
		t.Fatal("raw path in journal")
	}
	state, e := replay(records, true)
	mustOK(t, e)
	mustOK(t, restore(tx, records, state, ""))
	mustOK(t, compareProjection(tx, item.Project, state))
	local, e := get(tx, item.ID)
	mustOK(t, e)
	if local.Evidence != original {
		t.Fatal("lost local evidence")
	}
}
func TestCheckpointMigration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WT_HOME", dir)
	db, e := sql.Open("sqlite", filepath.Join(dir, "tasks.db"))
	mustOK(t, e)
	_, e = db.Exec(schema + hierarchy + planning + ledgerSchema)
	mustOK(t, e)
	_, e = db.Exec("INSERT INTO authority VALUES('demo','site','existing','target','{}')")
	mustOK(t, e)
	mustOK(t, db.Close())
	s := testDB(t)
	var mode string
	var count int
	mustOK(t, s.QueryRow("SELECT mode,(SELECT count(*) FROM checkpoints) FROM authority").Scan(&mode, &count))
	if mode != "site" || count != 0 {
		t.Fatal("lost prior binding or invented a checkpoint")
	}
}
func TestV3Migration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WT_HOME", dir)
	db, e := sql.Open("sqlite", filepath.Join(dir, "tasks.db"))
	mustOK(t, e)
	_, e = db.Exec(schema + hierarchy + planning)
	mustOK(t, e)
	terms := readyTask("Original")
	_, e = db.Exec(`INSERT INTO tasks(id,title,project,priority,description,limits_text,check_text,assignee,claim_hash,expires,created,updated)
 VALUES('wt-0000000001','Original','demo',2,?,?,?,'worker',?,unixepoch()+300,1,2)`, terms.Description, terms.Limits, terms.Check, hash("legacy"))
	mustOK(t, e)
	_, e = db.Exec(`INSERT INTO tasks(id,title,project,priority,description,limits_text,check_text,parent,created,updated)
 VALUES('wt-0000000002','Child','demo',1,'','','','wt-0000000001',2,3);
 INSERT INTO deps VALUES('wt-0000000002','wt-0000000001');
 INSERT INTO events VALUES(123,'wt-0000000001',4,'note','Sam','Preserve me');
 INSERT INTO events VALUES(130,'wt-0000000002',5,'add','Lee','Child');`)
	mustOK(t, e)
	mustOK(t, db.Close())
	store := testDB(t)
	tx, e := store.Begin()
	mustOK(t, e)
	all, heads, e := audit(tx, "demo")
	mustOK(t, e)
	state, e := replay(all, true)
	mustOK(t, e)
	mustOK(t, compareProjection(tx, "demo", state))
	if len(all) != 4 || len(heads) != 1 || state["wt-0000000001"].State.LatestNote != "Sam: Preserve me" || state["wt-0000000002"].State.Parent != "wt-0000000001" || !strings.Contains(all[0].Payload, `"legacy":123`) {
		t.Fatal("lost migrated data")
	}
	if _, e = tx.Exec("DELETE FROM changes"); e == nil {
		t.Fatal("history can be erased")
	}
	mustOK(t, tx.Rollback())
	_, e = store.Change("claim", "wt-0000000001", params{"agent": "other"})
	if e == nil {
		t.Fatal("lost old claim")
	}
	_, e = store.Change("release", "wt-0000000001", params{"agent": "worker", "claim": "legacy"})
	mustOK(t, e)
	var old string
	mustOK(t, store.QueryRow("SELECT note FROM events WHERE id=123").Scan(&old))
	if old != "Preserve me" {
		t.Fatal("legacy note lost")
	}
	again := testDB(t)
	events, e := loadRecords(again, "demo")
	mustOK(t, e)
	if len(events) != 5 {
		t.Fatal("migration repeated")
	}
}

func TestFencedRetry(t *testing.T) {
	t.Setenv("WT_HOME", t.TempDir())
	t.Setenv("WT_SESSION", "")
	t.Setenv("WT_OP", "")
	s := testDB(t)
	task, e := add(s.DB, "owner", readyTask("Compare"))
	mustOK(t, e)
	grant, e := s.Change("claim", task.ID, params{"agent": "Sam"})
	mustOK(t, e)
	auth := params{"claim": grant.Claim, "agent": "Sam"}
	if _, e = s.Change("verify", task.ID, params{"claim": grant.Claim, "agent": "Other"}); !errors.Is(e, errStale) {
		t.Fatal("borrowed a different session")
	}
	t.Setenv("WT_OP", "renew-once")
	_, e = s.Change("renew", task.ID, auth)
	mustOK(t, e)
	t.Setenv("WT_OP", "release-once")
	_, e = s.Change("release", task.ID, auth)
	mustOK(t, e)
	t.Setenv("WT_OP", "renew-once")
	if _, e = s.Change("renew", task.ID, auth); !errors.Is(e, errStale) {
		t.Fatal("stale acknowledgement")
	}
}
func TestPolicyAndFences(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WT_HOME", dir)
	s := testDB(t)
	terms := readyTask("Review")
	terms.Project = "demo"
	task, e := add(s.DB, "worker", terms)
	mustOK(t, e)
	path := filepath.Join(dir, "policy.toml")
	mustOK(t, os.WriteFile(path, []byte("[project.demo]\nrenewal='deny'\ntakeover='review'\nlate='reject'\n"), 0600))
	grant, e := s.Change("claim", task.ID, params{"agent": "Sam"})
	mustOK(t, e)
	auth := params{"claim": grant.Claim, "agent": "Sam"}
	if _, e = s.Change("renew", task.ID, auth); e == nil {
		t.Fatal("renewed")
	}
	for _, sql := range []string{"generation=generation+1", "number=number+1", "revision=revision+1", "session='another'", "expires=expires+10"} {
		tx, e := s.Begin()
		mustOK(t, e)
		_, e = tx.Exec("UPDATE tasks SET " + sql)
		mustOK(t, e)
		if validLease(tx, request{Session: grant.Session, Body: auth}, task.ID) {
			t.Fatal("accepted stale " + sql)
		}
		mustOK(t, tx.Rollback())
	}
	_, e = s.Exec("UPDATE tasks SET expires=1")
	mustOK(t, e)
	if _, e = s.Change("claim", task.ID, params{"agent": "other"}); e == nil {
		t.Fatal("takeover before review")
	}
	auth["evidence"] = "late"
	if _, e = s.Change("submit", task.ID, auth); !errors.Is(e, errStale) {
		t.Fatal(e)
	}
	mustOK(t, os.WriteFile(path, []byte("[default]\nauthority='site'\n"), 0600))
	if _, e = s.Change("claim", task.ID, auth); e == nil {
		t.Fatal("site policy fell back to local")
	}
}

// The simulated link controls delivery only. Both endpoints run the real
// exchange code and the site uses the same decision worker as PostgreSQL.
type testLink struct {
	sync.Mutex
	fault   string
	site    siteInput
	rng     *rand.Rand
	delayed []changeRecord
}

func (link *testLink) set(s string) { link.Lock(); defer link.Unlock(); link.fault = s }
func (link *testLink) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	link.Lock()
	defer link.Unlock()
	var msg struct {
		Mode   string
		Client packet
	}
	if link.fault == "partition" || json.NewDecoder(r.Body).Decode(&msg) != nil {
		w.WriteHeader(503)
		return
	}
	send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if msg.Mode == "who" {
		send(params{"account": "owner", "exists": len(link.site.History) > 0})
		return
	}
	client := msg.Client
	if len(client.Known) > 0 || (client.Mode == "reconcile" && (client.Cursor == 0 || len(client.Head) != 64)) {
		w.WriteHeader(400)
		return
	}
	if client.Mode == "connect" {
		link.site.Policy = client.Policy
	}
	if len(client.Events) > 0 {
		client.Events = append(client.Events, client.Events[0])
		link.rng.Shuffle(len(client.Events), func(i, j int) { client.Events[i], client.Events[j] = client.Events[j], client.Events[i] })
	}
	link.site.Client = client
	d, e := siteDecision(link.site)
	if e != nil {
		send(params{"error": e.Error()})
		return
	}
	link.site.History = append(link.site.History, d.Append...)
	link.site.Heads = d.Answer.Heads
	events := d.Answer.Events
	switch link.fault {
	case "drop":
		w.WriteHeader(503)
		return
	case "delay":
		link.delayed = slices.Clone(events)
		w.WriteHeader(503)
		return
	case "corrupt":
		if len(events) > 0 {
			events[0].Payload = "{}"
		}
	case "missing":
		if len(events) > 0 {
			events = events[1:]
		}
	default:
		events = append(events, link.delayed...)
		link.delayed = nil
		if len(events) > 0 {
			events = append(events, events[0])
		}
		link.rng.Shuffle(len(events), func(i, j int) { events[i], events[j] = events[j], events[i] })
	}
	d.Answer.Events = events
	send(d.Answer)
}

func TestTransport(t *testing.T) {
	t.Setenv("WT_OP", "")
	link := &testLink{site: siteInput{Secret: randomID(32)}, rng: rand.New(rand.NewSource(412))}
	server := httptest.NewServer(link)
	defer server.Close()
	open := func() local {
		t.Setenv("WT_HOME", t.TempDir())
		s := testDB(t)
		mustOK(t, storeConnection(connection{Origin: server.URL, Token: "wt1_" + strings.Repeat("x", 43)}))
		return s
	}
	a := open()
	terms := readyTask("Check terms")
	terms.Project = "demo"
	task, e := add(a.DB, "owner", terms)
	mustOK(t, e)
	_, e = add(a.DB, "owner", terms)
	mustOK(t, e)
	do := func(s local, mode, fault string) {
		t.Helper()
		link.set(fault)
		e := exchange(s.DB, mode, "demo", nil)
		if (fault == "") != (e == nil) {
			t.Fatalf("%s %s %v", mode, fault, e)
		}
	}
	do(a, "connect", "drop")
	do(a, "connect", "")
	b := open()
	do(b, "join", "missing")
	do(b, "join", "corrupt")
	if records, _ := loadRecords(b, "demo"); len(records) != 0 {
		t.Fatal("partial import")
	}
	do(b, "join", "")
	link.set("partition")
	if _, e = a.Change("claim", task.ID, params{"agent": "Sam"}); e == nil {
		t.Fatal("partition granted a claim")
	}
	for _, db := range []local{a, b} {
		for i := 0; i < 3; i++ {
			_, e = db.Change("note", task.ID, params{"note": "memo", "agent": "Sam"})
			mustOK(t, e)
		}
	}
	do(a, "reconcile", "delay")
	do(b, "reconcile", "drop")
	status := readOutput(t, "sync", "status", "--project", "demo", "--json")
	var snapshot struct {
		Authority string
		Pending   int
		Head      string
		Enabled   bool
	}
	mustOK(t, json.Unmarshal([]byte(status), &snapshot))
	if snapshot.Authority != "site" || snapshot.Pending != 3 || snapshot.Enabled || snapshot.Head == "" || strings.Contains(status, "wt1_") {
		t.Fatal("invalid offline project status")
	}
	do(a, "reconcile", "")
	do(b, "reconcile", "")
	ra, e := loadRecords(a, "demo")
	mustOK(t, e)
	rb, e := loadRecords(b, "demo")
	mustOK(t, e)
	x, ha, e := ordered("demo", ra)
	mustOK(t, e)
	y, hb, e := ordered("demo", rb)
	mustOK(t, e)
	if encode(x) != encode(y) || !slices.Equal(ha, hb) || len(x) != 15 {
		t.Fatal("replicas lost events or diverged")
	}
	before := x[len(x)-1]
	forged := before
	forged.Op = randomID(32)
	forged.Action = "claim"
	forged.Parents = ha
	forged.Hash = forged.digest()
	link.Lock()
	defer link.Unlock()
	probe := link.site
	probe.Client = packet{Mode: "reconcile", Project: "demo", Events: []changeRecord{forged}}
	if _, e = siteDecision(probe); e == nil {
		t.Fatal("forged authority event")
	}
	if _, _, e = ordered("demo", append(x, changeRecord{})); e == nil {
		t.Fatal("invalid event accepted")
	}
}
