#!/bin/sh
set -eu
wt="${WT_TEST_BIN:-$PWD/dist/worktutor}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp" WT_MODE=local
unset WT_HOME WT_PROJECT WT_PROJECTS_FILE WT_AGENT WT_TOKEN WT_URL
mkdir -p "$HOME/client/docs" "$HOME/dotfiles" "$HOME/.worktutor"
cd "$HOME/client"
"$wt" context --json | node -e 'if(JSON.parse(require("fs").readFileSync(0)).project!==null)process.exit(1)'
test ! -e "$HOME/.worktutor/tasks.db"
test ! -e "$HOME/.worktutor/projects.toml"
"$wt" project create client --name "Client work"
"$wt" project link client
mv "$HOME/.worktutor/projects.toml" "$HOME/dotfiles/projects.toml"
ln -s "$HOME/dotfiles/projects.toml" "$HOME/.worktutor/projects.toml"
cd docs
"$wt" context --json | grep -q '"slug":"client"'
item=$("$wt" add "Check invitation" --silent)
"$wt" project rename client events
test -L "$HOME/.worktutor/projects.toml"
"$wt" list --status captured --project events |grep -q "$item"
"$wt" context --json |grep -q '"slug":"events"'
"$wt" show "$item" --json |grep -q '"project":"events"'
test -z "$(ls -A)"
echo 'Project workflow passed'
