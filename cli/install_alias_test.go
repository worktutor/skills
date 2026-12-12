package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAliasSearch(t *testing.T) {
	dir := t.TempDir()
	if got := conflictingAlias(dir, []string{dir}, true); got != "" {
		t.Fatal(got)
	}
	for _, name := range []string{"wt.exe", "wt.cmd", "wt.ps1", "wt.bat", "wt.com", "wt"} {
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "Microsoft", "WindowsApps")
			if err := os.MkdirAll(bin, 0755); err != nil {
				t.Fatal(err)
			}
			other := filepath.Join(bin, name)
			if err := os.WriteFile(other, nil, 0755); err != nil {
				t.Fatal(err)
			}
			if got := conflictingAlias(dir, []string{dir, bin}, true); got != other {
				t.Fatal(got)
			}
			if name == "wt" && conflictingAlias(dir, []string{bin}, false) != other {
				t.Fatal("shadowed wt")
			}
		})
	}
}
