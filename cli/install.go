package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/pflag"
)

// The npm build embeds the canonical skill. Ordinary Go builds stay independent.
var workFiles, tutorFiles fs.FS

func installWork(args []string) error {
	f := pflag.NewFlagSet("install", pflag.ContinueOnError)
	root := f.String("dir", "", "install the skills only, in this folder")
	check := f.Bool("check", false, "verify installed files without writing")
	help := f.BoolP("help", "h", false, "show help")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *help {
		fmt.Print("worktutor install [--dir DIR] [--check]\n", f.FlagUsages())
		return nil
	}
	if f.NArg() != 0 || (f.Changed("dir") && *root == "") {
		return errors.New("choose a skills directory, for example worktutor install --dir .agents/skills")
	}
	if workFiles == nil {
		return errors.New("this CLI-only build has no embedded skill. Use the WorkTutor package or npx skills add worktutor/skills --skill work")
	}
	full := !f.Changed("dir")
	if full {
		*root = "~/.agents/skills"
	}
	dir, err := folderArg(*root, false)
	if err != nil {
		return err
	}
	if err = placeSkill(dir, "work", workFiles, *check); err != nil {
		return err
	}
	if tutorFiles != nil {
		if err = placeSkill(dir, "tutor", tutorFiles, *check); err != nil {
			return err
		}
	}
	if full {
		if err = placeCommand("worktutor", *check); err != nil {
			return err
		}
		installAlias(*check)
	}
	if !*check {
		fmt.Println("Start a new AI chat. Try $work Draft a meeting invitation, or $tutor Help me give a clear goal.")
		fmt.Println("Sync is off by default. Use worktutor tutor for lessons. Use worktutor login to connect an online list.")
	}
	return nil
}
func placeSkill(dir, name string, workFiles fs.FS, check bool) error {
	dest := filepath.Join(dir, name)
	if _, err := os.Lstat(dest); err == nil {
		// Check all shipped files. Existing installs and links are never replaced.
		if err := fs.WalkDir(workFiles, ".", func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			want, err := fs.ReadFile(workFiles, name)
			if err != nil {
				return err
			}
			got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
			if err != nil || !bytes.Equal(want, got) {
				return fmt.Errorf("existing skill differs at %s. No files changed", name)
			}
			return nil
		}); err != nil {
			return err
		}
		fmt.Println("Files match", dest)
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if check {
		return fmt.Errorf("Skill is not installed at %s", dest)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".wt-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.CopyFS(stage, workFiles); err != nil {
		return err
	}
	if err := os.Rename(stage, dest); err != nil {
		return err
	}
	fmt.Println("Installed", name, "at", dest)
	return nil
}

func commandDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".local", "bin")

	if runtime.GOOS == "windows" {
		app := os.Getenv("APPDATA")
		if app == "" {
			app = filepath.Join(home, "AppData", "Roaming")
		}
		dir = filepath.Join(app, "npm")
	}
	return dir, nil
}

// Check the whole search path before creating a shortcut. Windows Terminal
// can use a zero-byte App Execution Alias. Never execute it to identify it.
func conflictingAlias(dir string, paths []string, windows bool) string {
	names := []string{"wt"}
	if windows {
		names = append(names, "wt.exe", "wt.com", "wt.cmd", "wt.bat", "wt.ps1")
	}
	for _, folder := range append([]string{dir}, paths...) {
		if folder == "" {
			folder = "."
		}
		for _, name := range names {
			path := filepath.Join(folder, name)
			if (!windows && name == "wt" && path == filepath.Join(dir, "wt")) ||
				(windows && name == "wt.exe" && strings.EqualFold(path, filepath.Join(dir, name))) {
				// placeCommand compares existing files here and uses exclusive create.
				continue
			}
			info, err := os.Lstat(path)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || windows || info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && info.Mode().Perm()&0111 != 0) {
				return path
			}
		}
	}
	return ""
}

func installAlias(check bool) {
	dir, err := commandDir()
	if err == nil {
		paths := filepath.SplitList(os.Getenv("PATH"))
		windows := runtime.GOOS == "windows"
		if windows {
			if app := os.Getenv("LOCALAPPDATA"); app != "" {
				paths = append(paths, filepath.Join(app, "Microsoft", "WindowsApps"))
			}
		}
		if path := conflictingAlias(dir, paths, windows); path != "" {
			fmt.Println("Use worktutor. Kept the existing wt command at", path)
			return
		}
		err = placeCommand("wt", check)
	}
	if err != nil {
		fmt.Println("Use worktutor. Skipped the optional wt alias.", err)
	}
}

// Use exclusive creation. Never edit a shell profile or replace a file.
func placeCommand(name string, check bool) error {
	dir, err := commandDir()
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dest := filepath.Join(dir, name)
	source, err := os.Executable()
	if err != nil {
		return err
	}
	if info, e := os.Lstat(dest); e == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("existing command at %s. No command replaced", dest)
		}
		a, e := os.ReadFile(source)
		if e != nil {
			return e
		}
		b, e := os.ReadFile(dest)
		if e != nil {
			return e
		}
		if !bytes.Equal(a, b) {
			return fmt.Errorf("a different command exists at %s. It was left in place. Use npx worktutor for this version", dest)
		}
		fmt.Println("Command matches", dest)
	} else if !os.IsNotExist(e) {
		return e
	} else if check {
		return fmt.Errorf("missing command at %s", dest)
	} else {
		if err = os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		src, err := os.Open(source)
		if err != nil {
			return err
		}
		defer src.Close()
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, src)
		closeErr := out.Close()
		if err = errors.Join(copyErr, closeErr); err != nil {
			os.Remove(dest)
			return err
		}
		fmt.Println("Installed", name, "at", dest)
	}
	// npx temporarily prepends its own bin. Check the permanent search path.
	found := false
	for _, part := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(part) == dir || (runtime.GOOS == "windows" && strings.EqualFold(part, dir)) {
			found = true
		}
	}
	if !found && (name == "worktutor" || name == "worktutor.exe") {
		fmt.Println("If worktutor is unavailable, use npx worktutor or add this folder to PATH:", dir)
	}
	return nil
}
