package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/pflag"
)

type project struct {
	ID      string   `toml:"id" json:"id"`
	Slug    string   `toml:"slug" json:"slug"`
	Name    string   `toml:"name" json:"name"`
	Folders []string `toml:"folders" json:"folders"`
}

type catalog struct {
	Version  int       `toml:"version"`
	Projects []project `toml:"project"`
}

func wtHome() (string, error) {
	dir := os.Getenv("WT_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".worktutor")
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("WT_HOME must be an absolute directory")
	}
	return dir, nil
}

func projectFile() (string, error) {
	if file := os.Getenv("WT_PROJECTS_FILE"); file != "" {
		if !filepath.IsAbs(file) {
			return "", errors.New("WT_PROJECTS_FILE must be an absolute path")
		}
		return file, nil
	}
	dir, err := wtHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "projects.toml"), nil
}

func (c catalog) find(ref string) *project {
	for i := range c.Projects {
		p := &c.Projects[i]
		if ref == p.Slug || ref == p.ID {
			return p
		}
	}
	return nil
}

var slugPattern = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,79}$")

func (c catalog) validate() error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported projects.toml version %d", c.Version)
	}
	refs := map[string]bool{}
	paths := map[string]string{}
	for _, p := range c.Projects {
		id, err := uuid.Parse(p.ID)
		if err != nil || id == uuid.Nil || id.String() != p.ID {
			return fmt.Errorf("invalid UUID for project %q", p.Slug)
		}
		if _, uuidErr := uuid.Parse(p.Slug); uuidErr == nil || !slugPattern.MatchString(p.Slug) || strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("invalid project %q: use a lower-case slug and nonempty name", p.Slug)
		}
		for _, ref := range []string{p.Slug, p.ID} {
			if refs[ref] {
				return fmt.Errorf("duplicate project reference %q", ref)
			}
			refs[ref] = true
		}
		for _, s := range p.Folders {
			path, err := expandFolder(s)
			if err != nil {
				return err
			}
			if other := paths[path]; other != "" {
				return fmt.Errorf("folder %q bound twice (%s, %s)", s, other, p.Slug)
			}
			paths[path] = p.Slug
		}
	}
	return nil
}

func readCatalog(file string) (catalog, error) {
	var c catalog
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if _, linkErr := os.Lstat(file); linkErr == nil {
			return c, fmt.Errorf("broken project file link: %s", file)
		}
		return catalog{Version: 1, Projects: []project{}}, nil
	}
	if err != nil {
		return c, err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return catalog{Version: 1, Projects: []project{}}, nil
	}
	if err = toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&c); err != nil {
		return c, fmt.Errorf("read %s: %w", file, err)
	}
	if c.Projects == nil {
		c.Projects = []project{}
	}
	return c, c.validate()
}

// Lock the target of a dotfiles link. Rename a complete file on the same volume.
func editCatalog(file string, edit func(*catalog) error) error {
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(file); err == nil {
		file = real
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lock := file + ".lock"
	f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("lock project file: %w", err)
	}
	// After rename a second writer may already own the lock path.
	saved := false
	defer func() {
		if !saved {
			f.Close()
			os.Remove(lock)
		}
	}()
	c, err := readCatalog(file)
	if err != nil {
		return err
	}
	if err = edit(&c); err != nil {
		return err
	}
	if err = c.validate(); err != nil {
		return err
	}
	if err = toml.NewEncoder(f).SetArraysMultiline(true).Encode(c); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(lock, file); err != nil {
		return err
	}
	saved = true
	return nil
}

const projectHelp = `worktutor project create SLUG [--name "Display name"]
worktutor project list
worktutor project link SLUG [FOLDER]
worktutor project unlink [FOLDER]
worktutor project rename SLUG NEW-SLUG [--name "Display name"]
worktutor project current [--project SLUG]
worktutor project adopt SLUG OLD-LABEL   Move local tasks with this exact label to the project
worktutor context [--project SLUG]

Add --json for machine output. Project commands manage ~/.worktutor/projects.toml.
Link a main checkout to include its Git worktrees. Link a worktree to override it.`

func projectCommand(args []string, mode string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(projectHelp)
		return nil
	}
	op := args[0]
	flags := pflag.NewFlagSet("project "+op, pflag.ContinueOnError)
	asJSON := flags.Bool("json", false, "JSON output")
	help := flags.BoolP("help", "h", false, "help")
	var name, ref string
	if op == "create" || op == "rename" {
		flags.StringVar(&name, "name", "", "display name")
	}
	if op == "current" {
		flags.StringVar(&ref, "project", "", "project slug or ID")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *help {
		fmt.Println(projectHelp)
		return nil
	}
	a := flags.Args()
	file, err := projectFile()
	if err != nil {
		return err
	}
	bad := errors.New(projectHelp)
	if op == "list" || op == "current" || op == "adopt" {
		c, err := readCatalog(file)
		if err != nil {
			return err
		}
		if op == "adopt" {
			return c.adopt(a, mode, *asJSON)
		}
		if len(a) != 0 {
			return bad
		}
		if op == "current" {
			ctx, err := c.resolve(ref, mode)
			if err != nil {
				return err
			}
			if *asJSON {
				return output(ctx)
			}
			if ctx.Project == nil {
				fmt.Println("No project")
				return nil
			}
			fmt.Printf("%s  %s  (%s)\n", ctx.Project.Slug, ctx.Project.Name, ctx.Resolution)
			return nil
		}
		if *asJSON {
			return output(c.Projects)
		}
		for _, p := range c.Projects {
			printProject(p)
		}
		return nil
	}

	var result project
	err = editCatalog(file, func(c *catalog) error {
		switch op {
		case "create":
			if len(a) != 1 {
				return bad
			}
			if name == "" {
				name = a[0]
			}
			result = project{ID: uuid.NewString(), Slug: a[0], Name: name, Folders: []string{}}
			c.Projects = append(c.Projects, result)
		case "rename":
			if len(a) != 2 {
				return bad
			}
			p := c.find(a[0])
			if p == nil {
				return fmt.Errorf("unknown project %q", a[0])
			}
			if name != "" {
				p.Name = name
			} else if p.Name == p.Slug {
				p.Name = a[1]
			}
			p.Slug = a[1]
			result = *p
		case "link", "unlink":
			return c.bind(op, a, &result)
		default:
			return bad
		}
		return nil
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return output(result)
	}
	printProject(result)
	return nil
}

func printProject(p project) {
	fmt.Printf("%s  %s  %s\n", p.Slug, p.Name, p.ID)
	for _, path := range p.Folders {
		fmt.Println("  " + path)
	}
}

func (c catalog) adopt(a []string, mode string, asJSON bool) error {
	if len(a) != 2 || a[1] == "" {
		return errors.New(projectHelp)
	}
	if mode != "local" {
		return errors.New("adopt requires local mode")
	}
	p := c.find(a[0])
	if p == nil {
		return fmt.Errorf("unknown project %q", a[0])
	}
	if _, err := uuid.Parse(a[1]); err == nil {
		return errors.New("cannot adopt a project UUID")
	}
	db, err := openDB()
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO events(task,at,actor,action,note) SELECT id,unixepoch(),'local','adopt','' FROM tasks WHERE project=?", a[1]); err != nil {
		return err
	}
	var n int64
	err = tx.QueryRow("SELECT count(*) FROM tasks WHERE project=?", a[1]).Scan(&n)
	if err != nil {
		return err
	}
	err = adoptHistory(tx, a[1], p.ID)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if n > 0 {
		autoSync(db)
	}
	if asJSON {
		return output(map[string]any{"project_id": p.ID, "adopted": n})
	}
	fmt.Printf("Adopted %d tasks into %s\n", n, p.Slug)
	return nil
}

func (c *catalog) bind(op string, a []string, result *project) error {
	var target *project
	if op == "link" {
		if len(a) == 0 {
			return errors.New(projectHelp)
		}
		target = c.find(a[0])
		if target == nil {
			return fmt.Errorf("unknown project %q", a[0])
		}
		a = a[1:]
	}
	if len(a) > 1 {
		return errors.New(projectHelp)
	}
	raw := "."
	if len(a) == 1 {
		raw = a[0]
	}
	path, err := folderArg(raw, op == "link")
	if err != nil {
		return err
	}
	for i := range c.Projects {
		p := &c.Projects[i]
		for j, s := range p.Folders {
			existing, err := expandFolder(s)
			if err != nil {
				return err
			}
			if existing != path {
				continue
			}
			if target == nil {
				p.Folders = slices.Delete(p.Folders, j, j+1)
			} else if p != target {
				return fmt.Errorf("folder is bound to %s. Unlink it first", p.Slug)
			}
			*result = *p
			return nil
		}
	}
	if target == nil {
		return fmt.Errorf("no exact binding for %s", path)
	}
	target.Folders = append(target.Folders, portable(path))
	*result = *target

	return nil
}
