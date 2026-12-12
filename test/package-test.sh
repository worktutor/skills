#!/bin/sh
# Test a local archive without consulting the user's npm cache or task data.
set -eu
umask 077
version=$(node -p 'require("./package.json").version')
pkg="$PWD/worktutor-$version.tgz"
tutor_version=$(node -p 'require("./dist/platform.json").tutor.version')
work_version=$(node -p 'require("./dist/platform.json").work.version')
src="$PWD/skills/work"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export PATH="$(dirname "$(node -p process.execPath)"):$PATH"
export HOME="$tmp" WT_MODE=local WT_HOME="$tmp/queue" npm_config_cache="$tmp/cache"
unset WT_PROJECTS_FILE WT_PROJECT WT_AGENT WT_CLAIM WT_TOKEN WT_URL
cd "$tmp"
npx --offline --yes --package="$pkg" worktutor install --dir .agents/skills
diff -r "$src" .agents/skills/work
diff -r "$src/../tutor" .agents/skills/tutor
test ! -e AGENTS.md
test ! -e "$WT_HOME"
npm install --offline --no-audit --no-fund --prefix "$tmp" "$pkg"
diff -r "$src" node_modules/worktutor/skills/work
diff -r "$src/../tutor" node_modules/worktutor/skills/tutor
test ! -e node_modules/.bin/wt
test -f node_modules/worktutor/.grok-plugin/marketplace.json
test -f node_modules/worktutor/test/ux/cold.cjs
test ! -e node_modules/worktutor/ux
wt="$tmp/node_modules/.bin/worktutor"
test "$("$wt" --version)" = "$(printf 'worktutor %s\nBundled Work %s\nBundled Tutor %s' "$version" "$work_version" "$tutor_version")"
"$wt" install --dir .agents/skills --check
echo "Local edits" >>.agents/skills/work/SKILL.md
if "$wt" install --dir .agents/skills 2>/dev/null; then exit 1; fi
grep -q 'Local edits' .agents/skills/work/SKILL.md
"$wt" onboard >preview
test ! -e AGENTS.md
"$wt" onboard --write
"$wt" onboard --write
cmp preview AGENTS.md
"$wt" prime --project meetings --json | grep -q 'No local backlog'
test ! -e "$WT_HOME"
id=$("$wt" add "Compare venues" --project meetings --silent)
"$wt" note "$id" "Check the revised quotes."
"$wt" prime "$id" --json | grep -q "revised quotes"
echo "Offline Work package checks passed"
