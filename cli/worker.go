//go:build coordination

package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// Private subprocess protocol. Do not open a user store in the site worker.
func init() {
	if len(os.Args) != 2 || os.Args[1] != "__engine" {
		return
	}
	var in siteInput
	if json.NewDecoder(os.Stdin).Decode(&in) != nil {
		os.Exit(2)
	}
	result, e := siteDecision(in)
	if e != nil {
		fmt.Println(encode(params{"rejected": e.Error()}))
	} else {
		fmt.Println(encode(result))
	}
	os.Exit(0)
}
