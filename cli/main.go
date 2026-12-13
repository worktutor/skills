package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Package builds set these from the two source manifests.
var cliVersion = "dev"
var workVersion string
var tutorVersion string

const usage = `worktutor — WorkTutor (optional alias: wt)

  --version                     Show the CLI and bundled Work versions
  tutor [NUMBER]                See free lessons or read one
  login | logout                Connect or disconnect a private online list
  audit PROJECT [--head HASH]   Check history and current tasks
  changes PROJECT               Read the verified history as JSON
  rebuild PROJECT               Recover task fields from checked history
  policy PROJECT                Show claim rules and authority
  connect PROJECT               Transfer a local project to the signed-in site
  disconnect PROJECT            Return claims to the original computer
  cancel-connect PROJECT        Cancel only a transfer the site has not accepted
  join PROJECT                  Get a site project on a new computer
  reconcile PROJECT             Send queued work and receive changes
  draft ID TEXT | evidence ID TEXT   Save material for review
  sync [--project NAME]         Exchange changes for a connected project
  sync on|off|status            Manage the optional read-only mirror
  online COMMAND                Use your online list for one command
  local COMMAND                 Use this computer for one command
  prime [ID] [--project NAME]   Read a project brief or resume one order
  onboard [--write]             Print guidance or append it to AGENTS.md
  install [--check]             Set up Work, Tutor and the worktutor command
  project --help                Manage projects and folder bindings
  context [--json]              Resolve the current project offline
  goal [text]                   Print an offline brief
  add TITLE [--parent ID]       Capture a request (alias: create)
  prepare --template            Print a blank JSON Work Order
  prepare ID --file FILE        Set terms from JSON (use - for stdin)
  list [--all] [--parent ID]    Find tasks across projects
  tree [ID] [--all]             Show related work by parent
  tree ID --deps                Trace prerequisite results
  show ID                       Show task details and links
  ready [PARENT]                List ready orders under a parent or across the project
  update ID [options]           Edit a task. See worktutor update --help
  dep add|remove A blocks B     Set or remove a dependency
  blocked [PARENT]              List tasks with open prerequisites
  next [PARENT] [--claim]       Find or claim one ready task
  start ID [-a AGENT]           Claim a specific task
  verify ID                     Check the current session and claim
  effects ID                    Flag possible external actions before work
  clear-effects ID --reason WHY Record the acceptor check after expiry
  renew ID | release ID         Use WT_CLAIM from a claim
  submit ID --evidence TEXT     Use WT_CLAIM to return a result
  review [PARENT]               List results for review
  defer ID YYYY-MM-DD           Hide from ready until a date (UTC)
  undefer ID                    Remove a deferral
  note ID TEXT                  Record a source, decision or handoff
  history ID | recap            Show recent events
  reopen ID [--reason TEXT]     Request a correction
  close ID [--reason TEXT]      Accept a return or dismiss a capture
  ui                            Serve a read-only backlog on localhost

  A folder binding selects a project. Use --global for all projects.
  For next --claim use a parent, a project, a binding or --global.
  Add --json for machine output. Priority ranges from 0 (first) to 4.
  Local default: ~/.worktutor/tasks.db (override with WT_HOME).
  Try worktutor add "Prepare for the meeting", then worktutor ui. Sync is off by default.`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "worktutor:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Println(`WorkTutor

  worktutor add "Plan the week"    Save a task
  worktutor list                   See unfinished work
  worktutor ui                     Open the work board
  worktutor tutor                  Find a lesson
  worktutor sync status            Check sharing with the website
  worktutor help                   See all commands`)
		return nil
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	cmd := args[0]
	if cmd == "--version" || cmd == "version" {
		if len(args) != 1 {
			return errors.New("usage: worktutor --version")
		}
		fmt.Println("worktutor", cliVersion)
		if workVersion != "" {
			fmt.Println("Bundled Work", workVersion)
			fmt.Println("Bundled Tutor", tutorVersion)
		}
		return nil
	}
	if cmd == "onboard" {
		return onboard(args[1:])
	}
	if cmd == "install" {
		return installWork(args[1:])
	}
	if cmd == "goal" {
		goal := strings.TrimSpace(strings.Join(args[1:], " "))
		if goal == "" {
			goal = "[What result do you need?]"
		}
		fmt.Printf("Goal: %s\nContext: [What must the AI know?]\nLimits: [What can the AI use or change?]\nCheck: [How will you check the result?]\n", goal)
		return nil
	}
	switch cmd {
	case "sync":
		return syncCommand(args[1:])
	case "login":
		return login(args[1:])
	case "logout":
		return logout(args[1:])
	case "tutor":
		return tutor(args[1:])
	}
	mode := os.Getenv("WT_MODE")
	if cmd == "local" || cmd == "online" {
		mode = "local"
		if cmd == "online" {
			mode = "remote"
		}
		args = args[1:]
		if len(args) == 0 {
			args = []string{"list"}
		}
		cmd = args[0]
	}
	if mode == "" {
		mode = "local"
	}
	if mode != "remote" && mode != "local" {
		return errors.New("unsupported mode")
	}
	switch cmd {
	case "audit", "changes", "rebuild", "policy", "connect", "cancel-connect", "disconnect", "join", "reconcile":
		if mode != "local" {
			return errors.New("use a local project for this command")
		}
		return historyCommand(cmd, args[1:])
	}
	if cmd == "prime" {
		return prime(args[1:], mode)
	}
	if cmd == "context" {
		return projectCommand(append([]string{"current"}, args[1:]...), mode)
	}
	if cmd == "project" {
		return projectCommand(args[1:], mode)
	}
	c, err := parse(cmd, args[1:])
	if err != nil || c.name == "help" {
		return err
	}
	file, err := projectFile()
	if err != nil {
		return err
	}
	registry, err := readCatalog(file)
	if err != nil {
		return err
	}
	if err = c.scope(registry, mode); err != nil {
		return err
	}
	if mode == "remote" {
		server, err := connectedServer()
		if err != nil {
			return err
		}
		return c.execute(projectBackend{server, registry})
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	return c.execute(projectBackend{local{db}, registry})
}
func output(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }
func summary(t Task) {
	fmt.Printf("%s  P%d  %-7s  ", t.ID, t.Priority, t.Status)
	if t.Project != "" {
		fmt.Printf("[%s] ", t.Project)
	}
	fmt.Print(t.Title)
	if t.LocalCopy {
		fmt.Print("  (read-only copy)")
	}
	if t.Due != "" {
		fmt.Print("  due ", t.Due)
	}
	if t.Status == "deferred" {
		fmt.Print("  resumes ", t.DeferUntil)
	}
	if len(t.Labels) > 0 {
		fmt.Print("  [", strings.Join(t.Labels, ", "), "]")
	}
	if len(t.BlockedBy) > 0 {
		fmt.Print("  after ", strings.Join(t.BlockedBy, ", "))
	}
	if t.Assignee != "" {
		fmt.Print("  ", t.Assignee, " until ", time.Unix(t.Expires, 0).Format(time.RFC3339))
	}
	fmt.Println()
}
