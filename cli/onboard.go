package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/pflag"
)

//go:embed onboarding.md
var onboarding string

func onboard(args []string) error {
	f := pflag.NewFlagSet("onboard", pflag.ContinueOnError)
	write := f.Bool("write", false, "append the optional instructions to AGENTS.md here")
	help := f.BoolP("help", "h", false, "show help")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *help {
		fmt.Print("worktutor onboard [--write]\n", f.FlagUsages())
		return nil
	}
	if f.NArg() != 0 {
		return errors.New("usage: worktutor onboard [--write]")
	}
	if !*write {
		fmt.Print(onboarding)
		return nil
	}
	const name = "AGENTS.md"
	info, err := os.Lstat(name)
	flags := os.O_WRONLY | os.O_APPEND
	if os.IsNotExist(err) {
		flags |= os.O_CREATE | os.O_EXCL
	} else if err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return errors.New("AGENTS.md must be a regular file")
	} else {
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if bytes.Contains(b, []byte(onboarding)) {
			fmt.Println("WorkTutor instructions already present.")
			return nil
		}
		if bytes.Contains(b, []byte("<!-- worktutor:")) || bytes.Contains(b, []byte("worktutor prime")) || bytes.Contains(b, []byte("wt prime")) {
			return errors.New("existing WorkTutor instructions found. Compare with worktutor onboard before editing")
		}
	}
	file, err := os.OpenFile(name, flags, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil {
		return err
	}
	if info != nil && (!os.SameFile(info, current) || info.Size() != current.Size()) {
		return errors.New("AGENTS.md changed. Check before retrying")
	}
	prefix := ""
	if current.Size() > 0 {
		prefix = "\n\n"
	}
	if _, err = file.WriteString(prefix + onboarding); err != nil {
		return err
	}
	fmt.Println("Added optional WorkTutor instructions to AGENTS.md.")
	return nil
}
