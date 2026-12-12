#!/bin/sh
set -eu
wt="$PWD/wt"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export WT_HOME="$tmp"
unset WT_CLAIM WT_AGENT
if [ "${WT_MODE:-local}" = remote ] && [ "${WT_TEST_REMOTE:-}" != isolated ]; then echo "Use an isolated test endpoint" >&2; exit 1; fi
before=$("$wt" add "Get approval" --project Marketing --silent)
after=$("$wt" create "Send announcement" --project Launch -p 0 --silent)
"$wt" dep add "$before" blocks "$after"
"$wt" blocked | grep -q "$after"
if "$wt" dep add "$after" blocks "$before"; then exit 1; fi
if "$wt" start "$after"; then exit 1; fi
"$wt" next | grep -q "$before"
"$wt" close "$before"
"$wt" next --claim --agent writer --json > "$tmp/result"
export WT_CLAIM=$(node -p 'JSON.parse(require("fs").readFileSync(process.argv[1])).claim' "$tmp/result")
test -n "$WT_CLAIM"
"$wt" renew "$after"
"$wt" submit "$after" --evidence "Reviewed the final copy"
unset WT_CLAIM
"$wt" review | grep -q "$after"
"$wt" close "$after"
"$wt" history "$after" | grep -q "Reviewed the final copy"
test "$("$wt" list --json)" = '[]'
