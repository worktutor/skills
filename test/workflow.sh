#!/bin/sh
set -eu
umask 077
wt="${WT_TEST_BIN:-$PWD/dist/worktutor}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export WT_HOME="$tmp"
unset WT_PROJECT WT_PROJECTS_FILE WT_CLAIM WT_AGENT
if [ "${WT_MODE:-local}" = remote ]; then
  case "${WT_TEST_REMOTE:-}/${WT_URL:-}" in
    isolated/http://127.0.0.1:*) ;;
    *) echo "Use an isolated loopback test endpoint" >&2; exit 1 ;;
  esac
fi
secret() {
  node -e 'const t=JSON.parse(require("fs").readFileSync(process.argv[1])); if(!t.claim || t.id!==process.argv[2])process.exit(1);process.stdout.write(t.claim)' "$tmp/result" "$1"
}
plan=$("$wt" add "Plan the team meeting" --project Events --silent)
room=$("$wt" add "Select the room" --parent "$plan" --silent)
before=$("$wt" add "Compare offers" --parent "$room" --silent)
"$wt" list --parent "$plan" | grep -q "$room"
test "$("$wt" list --parent "$plan" --json | node -p 'JSON.parse(require("fs").readFileSync(0)).length')" = 1
"$wt" tree "$plan" --json | node -e 'const rows=JSON.parse(require("fs").readFileSync(0)); if(rows.length!==3||rows[2].project!=="Events"||rows[2].depth!==2)process.exit(1)'
if "$wt" update "$plan" --parent "$before" > "$tmp/result" 2>&1; then exit 1; fi
"$wt" update "$before" --parent none
"$wt" update "$before" --parent "$room"
"$wt" note "$room" "Lee will choose after the comparison."
"$wt" history "$room" | grep -q "Lee will choose"
"$wt" show "$room" | grep -q "Latest note: .*Lee will choose"
after=$("$wt" create "Draft the meeting note" --project Office -p 0 --silent)
"$wt" list --status captured | grep -q "$after"
test "$("$wt" ready --json)" = '[]'
if "$wt" start "$before" > "$tmp/result" 2>&1; then exit 1; fi
if "$wt" next --claim --global > "$tmp/result" 2>&1; then exit 1; fi
"$wt" prepare "$before" --file examples/venue.json
"$wt" update "$before" --label events --label venue --due 2001-01-01
"$wt" list --overdue --label venue | grep -q "$before"
test "$("$wt" list --label finance --json)" = '[]'
"$wt" defer "$before" 2099-01-01
"$wt" list --status deferred --label events | grep -q "$before"
"$wt" prime --project Events --json | node -e 'const b=JSON.parse(require("fs").readFileSync(0)); if(b.counts.deferred!==1 || b.counts.ready!==0 || b.overdue!==1 || b.items.length!==3)process.exit(1)'
if "$wt" start "$before" > "$tmp/result" 2>&1; then exit 1; fi
if "$wt" next "$plan" --claim --label venue > "$tmp/result" 2>&1; then exit 1; fi
"$wt" undefer "$before"
"$wt" ready "$plan" --label venue | grep -q "$before"
"$wt" prime "$room" --json | grep -q 'Lee will choose'
"$wt" update "$before" --due none
test "$("$wt" list --overdue --json)" = '[]'

node -e 'const o=require("./examples/venue.json");o.result="Draft the room recommendation.";o.quantity="One paragraph.";o.prerequisites="Accepted comparison.";o.quality="Recommend only a room that fits 20.";o.evidence="Cite the comparison.";console.log(JSON.stringify(o))' > "$tmp/next.json"
"$wt" dep add "$before" blocks "$after"
"$wt" prepare "$after" --file - < "$tmp/next.json"
"$wt" tree "$after" --deps | grep -q "$before"
"$wt" show "$before" | grep -q "Blocks: $after"
"$wt" blocked | grep -q "$after"
if "$wt" dep add "$after" blocks "$before" > "$tmp/result" 2>&1; then exit 1; fi
if "$wt" start "$after" > "$tmp/result" 2>&1; then exit 1; fi
"$wt" ready "$plan" | grep -q "$before"
"$wt" next "$room" | grep -q "$before"
"$wt" next "$plan" --label venue --claim --agent Sam --json > "$tmp/result"
"$wt" prime "$before" --json | node -e 'const fs=require("fs"); const b=JSON.parse(fs.readFileSync(0));const claim=JSON.parse(fs.readFileSync(process.argv[1])).claim;if (b.items.length!==1 || b.items[0].claimed_by!=="Sam" || !b.items[0].claim_expires || JSON.stringify(b).includes(claim)) process.exit(1)' "$tmp/result"
claim=$(secret "$before")
WT_CLAIM="$claim" "$wt" submit "$before" -a Sam --evidence "Offer A 24 seats USD 80 fits. B 16 seats USD 60 does not."
"$wt" blocked | grep -q "$after"
"$wt" review "$plan" | grep -q "$before"
"$wt" reopen "$before" --agent Lee --reason "Show the seat differences"
"$wt" prime "$before" | grep -q "Show the seat differences"
"$wt" start "$before" --agent Sam --json > "$tmp/result"
claim=$(secret "$before")
WT_CLAIM="$claim" "$wt" submit "$before" -a Sam --evidence "A 24 seats USD 80, 4 spare. B 16 seats USD 60, 4 short."
"$wt" close "$before" --agent Lee --reason "Both rows and calculations checked"
"$wt" history "$before" | grep -q "Show the seat differences"
"$wt" history "$before" | grep -q "Both rows and calculations checked"
if "$wt" next "$plan" --claim --agent Sam --json > "$tmp/result" 2>&1; then exit 1; fi
"$wt" close "$room" --reason "Finish grouping"
"$wt" close "$plan" --reason "Finish grouping"
"$wt" next --claim --global --agent Sam --json > "$tmp/result"
claim=$(secret "$after")
WT_CLAIM="$claim" "$wt" renew "$after" -a Sam
WT_CLAIM="$claim" "$wt" submit "$after" -a Sam --evidence "Only A fits 20, per the accepted comparison."
unset claim
"$wt" review | grep -q "$after"
"$wt" close "$after" --agent Lee --reason "Recommendation matches comparison"
"$wt" history "$after" | grep -q "Only A fits"
test "$("$wt" list --json)" = '[]'
echo "Work Order workflow passed"
