//go:build simulation

package main

import (
	"os"
	"strconv"
)

func init() {
	if n, e := strconv.ParseInt(os.Getenv("WT_TEST_CLOCK"), 10, 64); e == nil {
		clock = func() int64 { return n }
	}
	checkpoint = func(phase string) {
		if os.Getenv("WT_TEST_CRASH") == phase {
			os.Exit(93)
		}
	}
}
