package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/spf13/pflag"
)

type lesson struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Position int    `json:"position"`
	Version  int    `json:"version"`
	Body     string `json:"body,omitempty"`
}

var lessonID = regexp.MustCompile("^[a-z][a-z0-9-]{0,79}$")

func plain(v string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, v)
}

// Lessons are public. Do not include the Tasks credential, home or project.
func lessonCall(site, tool string, args params, verbose bool, out any) error {
	const version = "2026-07-28"
	body, _ := json.Marshal(params{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": params{"name": tool, "arguments": args, "_meta": params{"io.modelcontextprotocol/protocolVersion": version, "io.modelcontextprotocol/clientCapabilities": params{}}}})
	req, err := http.NewRequest("POST", site+"/mcp", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", version)
	req.Header.Set("Mcp-Method", "tools/call")
	req.Header.Set("Mcp-Name", tool)
	resp, err := siteClient().Do(req)
	if err != nil {
		reason := "connection failed"
		if os.IsTimeout(err) {
			reason = "timeout"
		}
		if verbose {
			fmt.Fprintln(os.Stderr, "WorkTutor", tool, site+"/mcp", reason)
		}
		return errors.New("lessons are unavailable. Use worktutor tutor --offline or $tutor in your chat")
	}
	defer resp.Body.Close()
	if verbose {
		fmt.Fprintln(os.Stderr, "WorkTutor", tool, site+"/mcp", resp.StatusCode)
	}
	var rpc struct {
		Result struct {
			Structured json.RawMessage `json:"structuredContent"`
			IsError    bool            `json:"isError"`
		}
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rpc) != nil || rpc.Result.IsError || json.Unmarshal(rpc.Result.Structured, out) != nil {
		return errors.New("could not read this lesson. Use worktutor tutor --offline for practice")
	}
	return nil
}

func tutor(args []string) error {
	f := pflag.NewFlagSet("tutor", pflag.ContinueOnError)
	offline := f.Bool("offline", false, "practise with three short exercises on this computer")
	jsonMode := f.Bool("json", false, "print JSON")
	verbose := f.Bool("verbose", false, "show the public lesson request and status")
	help := f.BoolP("help", "h", false, "show help")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *help {
		fmt.Print("worktutor tutor [number or lesson ID] [--offline] [--json] [--verbose]\n", f.FlagUsages())
		return nil
	}
	if f.NArg() > 1 {
		return errors.New("try worktutor tutor or worktutor tutor 1")
	}
	if *offline {
		return practise(f.Arg(0), *jsonMode)
	}
	site, err := website()
	if err != nil {
		return err
	}
	var list struct {
		Lessons []lesson `json:"lessons"`
	}
	if err = lessonCall(site, "list_lessons", params{}, *verbose, &list); err != nil {
		return err
	}
	if len(list.Lessons) == 0 {
		return errors.New("no lessons available. Use $tutor for offline help")
	}
	if f.NArg() == 0 || f.Arg(0) == "list" {
		if *jsonMode {
			return output(list)
		}
		fmt.Println("Free lessons from", site)
		for i, l := range list.Lessons {
			fmt.Printf("%d. %s\n   %s\n", i+1, plain(l.Title), plain(l.Summary))
		}
		fmt.Println("Read a lesson with worktutor tutor 1. Use $tutor in your chat to practise.")
		return nil
	}
	for i, l := range list.Lessons {
		if f.Arg(0) != l.Slug && f.Arg(0) != strconv.Itoa(i+1) {
			continue
		}
		if !lessonID.MatchString(l.Slug) {
			break
		}
		var detail lesson
		if err = lessonCall(site, "get_lesson", params{"slug": l.Slug}, *verbose, &detail); err != nil {
			return err
		}
		if detail.Slug != l.Slug || detail.Body == "" {
			return errors.New("unexpected lesson response")
		}
		if *jsonMode {
			return output(detail)
		}
		fmt.Printf("%s\n\n%s\n\nTo save completion, open %s/lessons/%s\n", plain(detail.Title), plain(detail.Body), site, detail.Slug)
		return nil
	}
	return errors.New("choose a lesson from worktutor tutor")
}

// These short exercises stay local. They do not represent completed website lessons.
func practise(number string, jsonMode bool) error {
	exercises := []string{
		"Set a useful goal. Replace “Help with the meeting” with a request for one result. Name who will use it and how they can check it.",
		"Give context and limits. Give the assistant two room offers. State the seat count you need. Keep the booking decision for yourself.",
		"Check the result. Compare every seat count and price with its offer. If one is missing, ask for a correction before you accept the comparison.",
	}
	first := 1
	if number != "" && number != "list" {
		i, err := strconv.Atoi(number)
		if err != nil || i < 1 || i > len(exercises) {
			return errors.New("choose exercise 1, 2 or 3")
		}
		first = i
		exercises = exercises[i-1 : i]
	}
	if jsonMode {
		return output(params{"source": "offline", "exercises": exercises})
	}
	fmt.Println("Offline practice · No progress is saved")
	for i, v := range exercises {
		fmt.Printf("\n%d. %s\n", i+first, v)
	}
	fmt.Println("\nTry your answer with $tutor in your AI chat.")
	return nil
}
