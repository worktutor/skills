package main

import (
	"errors"
	"fmt"
	"strings"
)

// Use flat rows for large trees. Depth preserves the order for JSON clients.
type treeRow struct {
	Task
	Depth     int  `json:"depth"`
	Reference bool `json:"reference,omitempty"`
}

// Include closed ancestors when an unfinished descendant needs context.
// The input order already reflects queue priority.
func outline(tasks []Task, all bool) []treeRow {
	byID := make(map[string]Task, len(tasks))
	children := map[string][]string{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	keep := map[string]bool{}
	for _, t := range tasks {
		parent := t.Parent
		if _, ok := byID[parent]; !ok {
			parent = ""
		}
		children[parent] = append(children[parent], t.ID)
		if all || t.Status != "closed" {
			for id := t.ID; id != "" && !keep[id]; id = byID[id].Parent {
				keep[id] = true
			}
		}
	}
	rows := make([]treeRow, 0, len(tasks))
	var visit func(string, int)
	visit = func(parent string, depth int) {
		for _, id := range children[parent] {
			if keep[id] {
				rows = append(rows, treeRow{Task: byID[id], Depth: depth})
				visit(id, depth+1)
			}
		}
	}
	visit("", 0)
	return rows
}

// A prerequisite can serve more than one result. Expand it once and show
// references on other paths. Follow only explicit links, even across projects.
func prerequisites(s backend, root Task) ([]treeRow, error) {
	seen := map[string]Task{}
	rows := []treeRow{}
	var visit func(Task, int) error
	visit = func(t Task, depth int) error {
		_, known := seen[t.ID]
		rows = append(rows, treeRow{Task: t, Depth: depth, Reference: known})
		if known {
			return nil
		}
		seen[t.ID] = t
		for _, id := range t.Depends {
			child, ok := seen[id]
			if !ok {
				var err error
				child, err = s.Show(id)
				if err != nil {
					return err
				}
			}
			if err := visit(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	err := visit(root, 0)
	return rows, err
}

func (c command) printTree(s backend) error {
	f := c.filter
	f.Status = "all"
	var rows []treeRow
	if c.id != "" {
		root, err := s.Show(c.id)
		if err != nil {
			return err
		}
		if root.Children == nil {
			return errors.New("the server does not support task trees")
		}
		if f.Project != "" && f.Project != root.Project && f.Project != root.ProjectID {
			return errors.New("task belongs to a different project. Use its project or --global")
		}
		if c.dependencies {
			rows, err = prerequisites(s, root)
			if err != nil {
				return err
			}
		} else {
			f.Under = c.id
			items, err := s.List(f)
			if err != nil {
				return err
			}
			rows = outline(append([]Task{root}, items...), true)
		}
	} else {
		items, err := s.List(f)
		if err != nil {
			return err
		}
		if len(items) > 0 && items[0].Children == nil {
			return errors.New("the server does not support task trees")
		}
		rows = outline(items, c.filter.Status == "all")
	}
	if c.json {
		return output(rows)
	}
	titles := map[string]string{}
	for _, r := range rows {
		titles[r.ID] = r.Title
	}
	for _, r := range rows {
		if r.Depth > 0 {
			fmt.Print(strings.Repeat("  ", r.Depth-1), "↳ ")
		}
		status := r.Status
		if status == "open" {
			status = "ready"
		}
		fmt.Printf("%s  [%s]  %s", r.Title, status, r.ID)
		if r.Reference {
			fmt.Println("  (see above)")
			continue
		}
		if r.Project != "" && (r.Depth == 0 || c.dependencies) {
			fmt.Print("  ", r.Project)
		}
		if !c.dependencies && len(r.BlockedBy) > 0 {
			waiting := []string{}
			for _, id := range r.BlockedBy {
				name := titles[id]
				if name == "" {
					name = id
				}
				waiting = append(waiting, name)
			}
			fmt.Print("  waits for ", strings.Join(waiting, ", "))
		}
		fmt.Println()
	}
	return nil
}
