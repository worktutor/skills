package main

import (
	"errors"
	"fmt"
	"github.com/spf13/pflag"
	"os"
	"strings"
	"time"
)

type command struct {
	name, id     string
	body         params
	filter       filter
	json, silent bool
}

func parse(name string, args []string) (command, error) {
	c := command{name: name, body: params{}}
	f := &c.filter
	flags := pflag.NewFlagSet(name, pflag.ContinueOnError)
	flags.BoolVar(&c.json, "json", false, "print JSON")
	help := flags.BoolP("help", "h", false, "show help")
	var input Task
	var all, claim bool
	var evidence string
	var ttl time.Duration
	switch name {
	case "create", "add", "update":
		flags.StringVar(&input.Project, "project", "", "project name")
		flags.IntVarP(&input.Priority, "priority", "p", 2, "priority (0 to 4)")
		flags.StringVarP(&input.Description, "description", "d", "", "context")
		flags.StringVar(&input.Limits, "limits", "", "work limits")
		flags.StringVar(&input.Check, "check", "", "result check")
		if name == "update" {
			flags.StringVar(&input.Title, "title", "", "new title")
		} else {
			flags.BoolVar(&c.silent, "silent", false, "print only the ID")
		}
	case "list", "ready", "next", "blocked", "review":
		flags.StringVar(&f.Project, "project", "", "project name")
		flags.StringVar(&f.Search, "search", "", "search text")
		if name == "list" {
			flags.BoolVar(&all, "all", false, "include closed tasks")
			flags.StringVar(&f.Status, "status", "", "open, active, blocked, review or closed")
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
	case "show", "close", "reopen", "dep", "start", "renew", "release", "ui":
	default:
		return c, fmt.Errorf("unknown command %q. See wt help", name)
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
	a := flags.Args()
	if input.Priority < 0 || input.Priority > 4 {
		return c, errors.New("priority must be 0 to 4")
	}
	if len(*actor) > 100 {
		return c, errors.New("agent name is too long")
	}
	switch name {
	case "add", "create", "update":
		if name == "update" {
			if len(a) != 1 {
				return c, errors.New("usage: wt update ID --title TEXT [other options]")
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
			} else if flags.Changed("ttl") {
				return c, errors.New("--ttl requires --claim")
			}
		}
	case "dep":
		if len(a) != 4 || a[2] != "blocks" || (a[0] != "add" && a[0] != "remove") {
			return c, errors.New("usage: wt dep add|remove ID blocks ID")
		}
		c.name = "depend"
		if a[0] == "remove" {
			c.name = "undepend"
		}
		c.id = a[3]
		c.body["prerequisite"] = a[1]
	default:
		if len(a) != 1 || a[0] == "" {
			return c, fmt.Errorf("usage: wt %s ID", name)
		}
		c.id = a[0]
		if name == "start" {
			c.name = "claim"
		}
		if name == "submit" {
			if strings.TrimSpace(evidence) == "" {
				return c, errors.New("use --evidence TEXT")
			}
			c.body["evidence"] = evidence
		}
		if name == "submit" || name == "release" || name == "renew" {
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
			fmt.Println(time.Unix(v.At, 0).Format(time.RFC3339), v.ID, v.Action, v.Actor, v.Note)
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
		for _, pair := range [][2]string{{"Context", t.Description}, {"Limits", t.Limits}, {"Check", t.Check}, {"Depends on", strings.Join(t.Depends, ", ")}, {"Evidence", t.Evidence}} {
			if pair[1] != "" {
				fmt.Printf("%s: %s\n", pair[0], pair[1])
			}
		}
	}
	return nil
}
