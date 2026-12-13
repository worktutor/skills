package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/pflag"
)

var labelPattern = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,47}$")

func validDay(day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return err == nil && !strings.HasPrefix(day, "0000")
}

type command struct {
	name, id                   string
	body                       params
	filter                     filter
	json, silent, dependencies bool
	global, explicit           bool
}

func parse(name string, args []string) (command, error) {
	c := command{name: name, body: params{}}
	f := &c.filter
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	flags.BoolVar(&c.json, "json", false, "print JSON")
	help := flags.BoolP("help", "h", false, "show help")
	var input Task
	var all, claim, clearLabels bool
	switch name {
	case "create", "add", "list", "ready", "next", "blocked", "review", "tree":
		flags.BoolVar(&c.global, "global", false, "ignore folder and environment project selection")
	}
	var evidence, file, reason string
	var template bool
	var ttl time.Duration
	switch name {
	case "tree":
		flags.StringVar(&f.Project, "project", "", "project name")
		flags.BoolVar(&all, "all", false, "include completed branches")
		flags.BoolVar(&c.dependencies, "deps", false, "follow prerequisites from one task instead of children")
	case "prepare":
		flags.StringVar(&file, "file", "", "JSON order file or - for stdin (replaces context, limits and check)")
		flags.BoolVar(&template, "template", false, "print a blank JSON order")
	case "create", "add", "update":
		flags.StringArrayVar(&input.Labels, "label", nil, "label (repeat to set several)")
		flags.StringVar(&input.Due, "due", "", "due date in YYYY-MM-DD (none to clear)")
		flags.StringVar(&input.Parent, "parent", "", "parent task ID (use none on update to detach)")
		flags.StringVar(&input.Project, "project", "", "project name")
		flags.IntVarP(&input.Priority, "priority", "p", 2, "priority (0 to 4)")
		flags.StringVarP(&input.Description, "description", "d", "", "context")
		flags.StringVar(&input.Limits, "limits", "", "work limits")
		flags.StringVar(&input.Check, "check", "", "result check")
		if name == "update" {
			flags.BoolVar(&clearLabels, "clear-labels", false, "remove all labels")
			flags.StringVar(&input.Title, "title", "", "new title")
		} else {
			flags.BoolVar(&c.silent, "silent", false, "print only the ID")
		}
	case "list", "ready", "next", "blocked", "review":
		flags.StringVar(&f.Project, "project", "", "project name")
		flags.StringVar(&f.Label, "label", "", "match one exact label")
		flags.StringVar(&f.Search, "search", "", "search text")
		if name == "list" {
			flags.BoolVar(&all, "all", false, "include closed tasks")
			flags.BoolVar(&f.Overdue, "overdue", false, "unfinished work past its due date")
			flags.StringVar(&f.Parent, "parent", "", "list immediate children of this task")
			flags.StringVar(&f.Status, "status", "", "captured, open, deferred, active, blocked, review or closed")
		}
		if name == "next" {
			flags.BoolVar(&claim, "claim", false, "reserve the next ready task")
		} else {
			flags.IntVar(&f.Limit, "limit", 0, "maximum results (0 for all)")
		}
	case "recap", "history":
		flags.IntVar(&f.Limit, "limit", 25, "number of events (1 to 200)")
	case "submit":
		flags.StringVar(&evidence, "evidence", "", "result or evidence reference")
	case "close", "reopen", "clear-effects":
		flags.StringVar(&reason, "reason", "", "record the decision in task history")
	case "verify", "effects", "defer", "undefer", "show", "note", "draft", "evidence", "dep", "start", "renew", "release", "ui":
	default:
		return c, fmt.Errorf("unknown command %q. See worktutor help", name)
	}
	if name == "next" || name == "start" || name == "renew" {
		flags.DurationVar(&ttl, "ttl", 30*time.Minute, "claim duration (1s to 24h)")
	}
	actor := flags.StringP("agent", "a", os.Getenv("WT_AGENT"), "agent name")
	if err := flags.Parse(args); err != nil {
		return c, err
	}
	if *help {
		fmt.Println(usage)
		fmt.Print(flags.FlagUsages())
		c.name = "help"
		return c, nil
	}
	c.explicit = flags.Changed("project")
	if c.global && c.explicit {
		return c, errors.New("choose either --global or --project")
	}
	a := flags.Args()
	if input.Priority < 0 || input.Priority > 4 {
		return c, errors.New("priority must be 0 to 4")
	}
	if len(*actor) > 100 {
		return c, errors.New("agent name is too long")
	}
	switch name {
	case "prepare":
		if template && len(a) == 0 && file == "" {
			c.name = "help"
			return c, printTemplate()
		}
		if template || len(a) != 1 || a[0] == "" || file == "" {
			return c, errors.New("usage: worktutor prepare ID --file ORDER.json or worktutor prepare --template")
		}
		fields, err := readOrder(file)
		if err != nil {
			return c, err
		}
		c.name, c.id, c.body = "update", a[0], fields
	case "tree":
		if len(a) > 1 || c.dependencies && len(a) != 1 {
			return c, errors.New("usage: worktutor tree [ID] [--all] or worktutor tree ID --deps")
		}
		if len(a) == 1 {
			if !validKey.MatchString(a[0]) {
				return c, errID
			}
			c.id = a[0]
		}
		if all {
			f.Status = "all"
		}
	case "defer", "undefer":
		if (name == "defer" && len(a) != 2) || (name == "undefer" && len(a) != 1) || !validKey.MatchString(a[0]) {
			return c, errors.New("usage: worktutor defer ID YYYY-MM-DD or worktutor undefer ID")
		}
		day := ""
		if name == "defer" {
			day = a[1]
			if !validDay(day) || day <= time.Now().UTC().Format(time.DateOnly) {
				return c, errors.New("choose a future UTC date in YYYY-MM-DD")
			}
		}
		c.name, c.id, c.body["defer_until"] = "update", a[0], day
	case "add", "create", "update":
		if flags.Changed("due") {
			if name == "update" && input.Due == "none" {
				input.Due = ""
			} else if !validDay(input.Due) {
				return c, errors.New("invalid due date. Use YYYY-MM-DD")
			}
			c.body["due"] = input.Due
		}
		if flags.Changed("label") || clearLabels {
			if clearLabels && len(input.Labels) > 0 {
				return c, errors.New("choose --label or --clear-labels")
			}
			if clearLabels {
				input.Labels = []string{}
			}
			for _, label := range input.Labels {
				if !labelPattern.MatchString(label) {
					return c, errors.New("use a lower-case label, up to 48 characters")
				}
			}
			slices.Sort(input.Labels)
			c.body["labels"] = slices.Compact(input.Labels)
		}
		if flags.Changed("parent") {
			if name == "update" && input.Parent == "none" {
				input.Parent = ""
			} else if !validKey.MatchString(input.Parent) {
				return c, errID
			}
			if c.global {
				return c, errors.New("use the parent project or an explicit matching project")
			}
			c.body["parent"] = input.Parent
		}
		if name == "update" {
			if len(a) != 1 {
				return c, errors.New("usage: worktutor update ID --title TEXT [other options]")
			}
			c.id = a[0]
		} else {
			c.name = "add"
			input.Title = strings.Join(a, " ")
		}
		for key, v := range map[string]any{"title": strings.TrimSpace(input.Title), "project": input.Project, "priority": input.Priority, "description": input.Description, "limits": input.Limits, "check": input.Check} {
			if name != "update" || flags.Changed(key) {
				c.body[key] = v
			}
		}
		if len(c.body) == 0 || c.body["title"] == "" {
			return c, errors.New("supply a nonempty title or fields to update")
		}
	case "list", "next", "ready", "review", "blocked", "ui", "recap":
		if flags.Changed("label") && !labelPattern.MatchString(f.Label) {
			return c, errors.New("invalid label")
		}
		if name == "list" && flags.Changed("parent") && !validKey.MatchString(f.Parent) {
			return c, errID
		}
		if len(a) == 1 && (name == "ready" || name == "next" || name == "blocked" || name == "review") {
			if !validKey.MatchString(a[0]) {
				return c, errID
			}
			f.Under = a[0]
			a = nil
		}
		if len(a) != 0 || f.Limit < 0 || all && f.Status != "" {
			return c, errors.New("check the filters or use --help")
		}
		if all {
			f.Status = "all"
		}
		if name == "ready" || name == "next" {
			f.Status = "open"
		}
		if name == "review" || name == "blocked" {
			f.Status = name
		}
		if name == "next" {
			f.Limit = 1
			if claim {
				c.name = "claim-next"
				c.body["project"] = f.Project
				c.body["search"] = f.Search
				if f.Label != "" {
					c.body["label"] = f.Label
				}
				if f.Under != "" {
					c.body["under"] = f.Under
				}
			} else if flags.Changed("ttl") {
				return c, errors.New("--ttl requires --claim")
			}
		}
	case "note", "draft", "evidence":
		if len(a) < 2 || strings.TrimSpace(strings.Join(a[1:], " ")) == "" {
			return c, errors.New("usage: worktutor " + name + " ID TEXT")
		}
		c.id = a[0]
		c.body["note"] = strings.TrimSpace(strings.Join(a[1:], " "))
	case "dep":
		if len(a) != 4 || a[2] != "blocks" || (a[0] != "add" && a[0] != "remove") {
			return c, errors.New("usage: worktutor dep add|remove ID blocks ID")
		}
		c.name = "depend"
		if a[0] == "remove" {
			c.name = "undepend"
		}
		c.id = a[3]
		c.body["prerequisite"] = a[1]
	default:
		if len(a) != 1 || a[0] == "" {
			return c, fmt.Errorf("usage: worktutor %s ID", name)
		}
		c.id = a[0]
		if flags.Changed("reason") {
			if strings.TrimSpace(reason) == "" {
				return c, errors.New("supply a decision reason")
			}
			c.body["reason"] = reason
		}
		if name == "start" {
			c.name = "claim"
		}
		if name == "submit" {
			if strings.TrimSpace(evidence) == "" {
				return c, errors.New("use --evidence TEXT")
			}
			c.body["evidence"] = evidence
		}
		if name == "verify" || name == "effects" || name == "submit" || name == "release" || name == "renew" {
			token := os.Getenv("WT_CLAIM")
			if token == "" {
				return c, errors.New("set WT_CLAIM to the token from the claim")
			}
			c.body["claim"] = token
		}
	}
	if (name == "history" || name == "recap") && (f.Limit < 1 || f.Limit > 200) {
		return c, errors.New("limit must be 1 to 200")
	}
	if c.name == "claim" || c.name == "claim-next" || c.name == "renew" {
		if ttl < time.Second || ttl > 24*time.Hour || ttl%time.Second != 0 {
			return c, errors.New("use a whole number of seconds from 1s to 24h")
		}
		c.body["ttl"] = int(ttl / time.Second)
		if !flags.Changed("ttl") {
			c.body["default_ttl"] = true
		}
	}
	if strings.TrimSpace(*actor) == "" {
		*actor = "local"
	}
	c.body["agent"] = *actor
	return c, nil
}

func (c command) execute(s backend) error {
	var t Task
	var err error
	switch c.name {
	case "tree":
		return c.printTree(s)
	case "ui":
		return serveUI(s)
	case "show":
		t, err = s.Show(c.id)
	case "history", "recap":
		events, e := s.History(c.id, c.filter.Limit)
		if e != nil {
			return e
		}
		if c.json {
			return output(events)
		}
		for _, v := range events {
			note := v.Note
			// Keep full terms in JSON. Decisions and handoffs should stand out in text.
			switch v.Action {
			case "add", "update", "claim", "claim-next":
				var terms struct{ Title string }
				if json.Unmarshal([]byte(v.Note), &terms) == nil && terms.Title != "" {
					note = terms.Title
				}
			}
			fmt.Println(time.Unix(v.At, 0).Format(time.RFC3339), v.ID, v.Action, v.Actor, note)
		}
		return nil
	case "list", "ready", "next", "review", "blocked":
		tasks, e := s.List(c.filter)
		if e != nil {
			return e
		}
		if c.name == "next" {
			if len(tasks) == 0 {
				return errors.New("no ready tasks")
			}
			t = tasks[0]
		} else {
			if c.json {
				return output(tasks)
			}
			for _, item := range tasks {
				summary(item)
			}
			return nil
		}
	default:
		t, err = s.Change(c.name, c.id, c.body)
	}
	if err != nil {
		return err
	}
	if c.json {
		return output(t)
	}
	if c.silent {
		fmt.Println(t.ID)
		return nil
	}
	summary(t)
	if t.Claim != "" {
		fmt.Println("WT_CLAIM=" + t.Claim)
	}
	if c.name == "show" || c.name == "next" || t.Claim != "" {
		for _, pair := range [][2]string{{"Parent", t.Parent}, {"Children", strings.Join(t.Children, ", ")}, {"Blocks", strings.Join(t.Blocks, ", ")}, {"Context", t.Description}, {"Limits", t.Limits}, {"Check", t.Check}, {"Depends on", strings.Join(t.Depends, ", ")}, {"Latest note", t.LatestNote}, {"Evidence", t.Evidence}} {
			if pair[1] != "" {
				fmt.Printf("%s: %s\n", pair[0], pair[1])
			}
		}
	}
	return nil
}
