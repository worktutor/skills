package main

import (
	"errors"

	"github.com/google/uuid"
)

// The v1 task stores accept a string project key. Registered projects use
// their UUID. Unregistered labels still work until the owner adopts them.
func (c catalog) key(ref string) string {
	if p := c.find(ref); p != nil {
		return p.ID
	}
	return ref
}

func (cmd *command) scope(c catalog, mode string) error {
	switch cmd.name {
	case "update":
		if ref, ok := cmd.body["project"].(string); ok {
			cmd.body["project"] = c.key(ref)
		}
		return nil
	case "add", "ready", "next", "claim-next", "list", "blocked", "review", "tree":
	default:
		return nil
	}
	ref := cmd.filter.Project
	if cmd.name == "add" {
		ref = cmd.body["project"].(string)
	}
	switch {
	case cmd.global:
		ref = ""
	case cmd.explicit:
		if ref == "" {
			return errors.New("empty --project. Use --global to skip folder discovery")
		}
		ref = c.key(ref)
	default:
		ctx, err := c.resolve("", mode)
		if err != nil {
			return err
		}
		if ctx.Project != nil {
			ref = ctx.Project.ID
		}
	}
	if cmd.name == "claim-next" && ref == "" && !cmd.global && cmd.filter.Under == "" {
		return errors.New("no project for this folder. Use --project or --global to claim work")
	}
	cmd.filter.Project = ref
	if cmd.name == "add" || cmd.name == "claim-next" {
		cmd.body["project"] = ref
	}
	return nil
}

type projectBackend struct {
	backend
	catalog
}

func (s projectBackend) display(t Task) Task {
	if p := s.find(t.Project); p != nil && p.ID == t.Project {
		t.ProjectID = p.ID
		t.Project = p.Slug
	} else if id, err := uuid.Parse(t.Project); err == nil && id.String() == t.Project {
		t.ProjectID = t.Project
	}
	return t
}

func (s projectBackend) List(f filter) ([]Task, error) {
	f.Project = s.key(f.Project)
	tasks, err := s.backend.List(f)
	for i := range tasks {
		tasks[i] = s.display(tasks[i])
	}
	return tasks, err
}

func (s projectBackend) Show(id string) (Task, error) {
	t, err := s.backend.Show(id)
	return s.display(t), err
}

func (s projectBackend) Change(action, id string, p params) (Task, error) {
	t, err := s.backend.Change(action, id, p)
	if store, ok := s.backend.(local); ok && err == nil && action != "verify" && t.Generation%2 == 1 {
		autoSync(store.DB)
	}
	return s.display(t), err
}
