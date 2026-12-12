package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// Keep the order readable to v1 clients. Identity, dependencies, limits and
// quality already have task fields. A title alone never authorizes a claim.
const orderHeader = "Jidoka Work System Work Order v1"

var orderTerms = []string{"purpose", "result", "quantity", "target", "resources", "authority", "prerequisites", "stop", "evidence", "assigner", "assignee", "verifier", "acceptor"}

func orderTemplate() map[string]string {
	fields := map[string]string{"quality": "", "limits": ""}
	for _, k := range orderTerms {
		fields[k] = ""
	}
	return fields
}

func printTemplate() error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(orderTemplate())
}

func label(key string) string { return strings.ToUpper(key[:1]) + key[1:] + ": " }

func readOrder(path string) (params, error) {
	var r io.Reader = os.Stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		r = file
	}
	dec := json.NewDecoder(r)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("expected a Work Order JSON object")
	}
	fields := orderTemplate()
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := k.(string)
		if !ok {
			return nil, errors.New("expected a term name")
		}
		if v, ok := fields[key]; !ok || v != "" {
			return nil, fmt.Errorf("unknown or repeated term %q", key)
		}
		var value string
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("%s needs text", key)
		}
		value = strings.TrimSpace(value)
		if !validLine(value) {
			return nil, fmt.Errorf("%s needs one nonempty line", key)
		}
		fields[key] = value
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("expected only one order")
	}
	return orderFields(fields)
}

func validLine(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n\x00")
}

func orderFields(fields map[string]string) (params, error) {
	lines := []string{orderHeader}
	for _, k := range orderTerms {
		if !validLine(fields[k]) {
			return nil, fmt.Errorf("missing or invalid %s", k)
		}
		lines = append(lines, label(k)+fields[k])
	}
	p := params{"description": strings.Join(lines, "\n"), "limits": fields["limits"], "check": fields["quality"]}
	for k, v := range p {
		text := v.(string)
		if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 16384 {
			return nil, fmt.Errorf("supply %s within 16384 characters", k)
		}
	}
	return p, nil
}

func prepared(description, limits, check string) bool {
	if !validLine(limits) || !validLine(check) {
		return false
	}
	lines := strings.Split(description, "\n")
	if len(lines) != len(orderTerms)+1 || lines[0] != orderHeader {
		return false
	}
	for i, k := range orderTerms {
		value, ok := strings.CutPrefix(lines[i+1], label(k))
		if !ok || !validLine(value) {
			return false
		}
	}
	return true
}
