package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type projectInfo struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}
type projectContext struct {
	SyncEnabled bool         `json:"sync_enabled"`
	Project     *projectInfo `json:"project"`
	Resolution  string       `json:"resolution"`
	Mode        string       `json:"mode"`
	Tracking    string       `json:"tracking"`
}

func expandFolder(s string) (string, error) {
	if s == "~" || strings.HasPrefix(s, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		s = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(s, "~"), "/"))
	}
	if !filepath.IsAbs(s) {
		return "", fmt.Errorf("folder %q must be absolute or start with ~/", s)
	}
	s = filepath.Clean(s)
	if real, err := filepath.EvalSymlinks(s); err == nil {
		return real, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	// A portable file can include directories that exist on another machine only.
	return s, nil
}

func folderArg(s string, requireDir bool) (string, error) {
	if s == "" {
		return "", errors.New("empty folder")
	}
	if s != "~" && !strings.HasPrefix(s, "~/") {
		abs, err := filepath.Abs(s)
		if err != nil {
			return "", err
		}
		s = abs
	}
	dir, err := expandFolder(s)
	if err != nil {
		return "", err
	}
	if requireDir {
		info, err := os.Stat(dir)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%s is not a directory", dir)
		}
	}
	return dir, nil
}

func portable(path string) string {
	home, err := expandFolder("~")
	if err != nil {
		return path
	}
	rel, err := filepath.Rel(home, path)
	if err == nil && rel == "." {
		return "~"
	}
	if err == nil && filepath.IsLocal(rel) {
		return "~/" + filepath.ToSlash(rel)
	}
	return path
}

// Only inherit a binding from the main checkout of this repository.
// Ignore environment overrides that could point Git at a different checkout.
func checkout(cwd string) (root, primary string) {
	cmd := exec.Command("git", "-C", cwd, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	b, err := cmd.Output()
	if err != nil {
		return "", ""
	}
	parts := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(parts) != 2 {
		return "", ""
	}
	root, err = expandFolder(parts[0])
	if err != nil {
		return "", ""
	}
	common, err := expandFolder(parts[1])
	if err != nil || filepath.Base(common) != ".git" {
		return root, ""
	}
	return root, filepath.Dir(common)
}

func (c catalog) resolve(ref, mode string) (projectContext, error) {
	on, _ := syncEnabled()
	ctx := projectContext{SyncEnabled: on, Mode: mode, Tracking: "explicit", Resolution: "none"}
	match := func(p *project, reason string) (projectContext, error) {
		ctx.Project = &projectInfo{p.ID, p.Slug, p.Name}
		ctx.Resolution = reason
		return ctx, nil
	}
	reason := "flag"
	if ref == "" {
		ref = os.Getenv("WT_PROJECT")
		reason = "environment"
	}
	if ref != "" {
		p := c.find(ref)
		if p == nil {
			return ctx, fmt.Errorf("unknown project %q", ref)
		}
		return match(p, reason)
	}
	paths := map[string]*project{}
	for i, p := range c.Projects {
		for _, f := range p.Folders {
			dir, err := expandFolder(f)
			if err != nil {
				return ctx, err
			}
			paths[dir] = &c.Projects[i]
		}
	}
	if len(paths) == 0 {
		return ctx, nil
	}
	cwd, err := folderArg(".", true)
	if err != nil {
		return ctx, err
	}
	if p := paths[cwd]; p != nil {
		return match(p, "folder")
	}
	root, primary := checkout(cwd)
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if p := paths[dir]; p != nil {
			return match(p, "parent")
		}
		if dir == root && primary != "" && primary != root {
			if p := paths[primary]; p != nil {
				return match(p, "git-worktree")
			}
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return ctx, nil
}
