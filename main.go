package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

const usage = `wt — WorkTutor

  goal [text]                   Print an offline brief
  add TITLE [--project NAME]    Create a task (alias: create)
  list [--all] [--search TEXT]  Find tasks across projects
  show ID                       Show task details
  ready                         List available tasks
  update ID [options]           Edit a task. See wt update --help
  dep add|remove A blocks B     Set or remove a dependency
  blocked                       List tasks with open prerequisites
  next [--claim] [-a AGENT]     Find or claim one ready task
  start ID [-a AGENT]           Claim a specific task
  renew ID | release ID         Use WT_CLAIM from a claim
  submit ID --evidence TEXT     Use WT_CLAIM to return a result
  review                        List results for review
  history ID | recap            Show recent events
  reopen ID                     Return a result for more work
  close ID                      Accept a result or finish a task
  ui                            Serve a read-only backlog on localhost

  Add --json for machine output. Priority ranges from 0 (first) to 4.
  Local default: ~/.worktutor/tasks.db (override with WT_HOME).
  Remote: set WT_MODE=remote, WT_URL and WT_TOKEN. No automatic sync.`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "wt:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Println(usage)
		return nil
	}
	cmd := args[0]
	if cmd == "goal" {
		goal := strings.TrimSpace(strings.Join(args[1:], " "))
		if goal == "" {
			goal = "[What result do you need?]"
		}
		fmt.Printf("Goal: %s\nContext: [What must the AI know?]\nLimits: [What can the AI use or change?]\nCheck: [How will you check the result?]\n", goal)
		return nil
	}
	if cmd == "login" {
		return errors.New("sign-in is not available in this version")
	}
	c, err := parse(cmd, args[1:])
	if err != nil || c.name == "help" {
		return err
	}
	switch os.Getenv("WT_MODE") {
	case "remote":
		server, err := newRemote(os.Getenv("WT_URL"), os.Getenv("WT_TOKEN"))
		if err != nil {
			return err
		}
		return c.execute(server)
	case "", "local":
	default:
		return errors.New("unsupported mode")
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	return c.execute(local{db})
}
func output(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }
func summary(t Task) {
	fmt.Printf("%s  P%d  %-7s  ", t.ID, t.Priority, t.Status)
	if t.Project != "" {
		fmt.Printf("[%s] ", t.Project)
	}
	fmt.Print(t.Title)
	if len(t.BlockedBy) > 0 {
		fmt.Print("  after ", strings.Join(t.BlockedBy, ", "))
	}
	if t.Assignee != "" {
		fmt.Print("  ", t.Assignee, " until ", time.Unix(t.Expires, 0).Format(time.RFC3339))
	}
	fmt.Println()
}
