#!/bin/sh
set -eu
case "$1" in
  /*) wt="$1" ;;
  *) wt="$PWD/$1" ;;
esac
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp"
unset WT_PROJECT WT_PROJECTS_FILE WT_MODE WT_HOME WT_AGENT WT_CLAIM WT_URL WT_TOKEN
mkdir "$tmp/one" "$tmp/two"
cd "$tmp/one"
"$wt" goal "Plan the event" | grep -q 'Goal: Plan the event'
test ! -d "$HOME/.worktutor"
id=$("$wt" add "Book a room" --project Events --silent)
test -n "$id"
cd "$tmp/two"
test "$("$wt" ready --json)" = "[]"
"$wt" list --status captured --json | grep -q "$id"
test -f "$HOME/.worktutor/tasks.db"
test -z "$(ls -A "$tmp/one" "$tmp/two" | grep -vE '(:$|^$)')"
"$wt" close "$id" >/dev/null
test "$("$wt" ready --json)" = "[]"
