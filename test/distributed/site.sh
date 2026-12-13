#!/bin/sh
set -eu
umask 077
root=$(CDPATH='' cd -- "$(dirname "$0")/../.." && pwd)
site=$(CDPATH='' cd -- "${1:?Supply the path to a trusted private site test checkout}" && pwd)
test -f "$site/test/work_tutor_web/controllers/coordination_test.exs"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export MIX_ENV=test
export WT_TEST_ORDER="$root/examples/venue.json"
export WT_TEST_BIN="$tmp/worktutor" WT_SIM_BIN="$tmp/sim" WT_ENGINE_BIN="$tmp/engine"
cd "$root/cli"
go build -o "$WT_TEST_BIN" .
go build -tags simulation -o "$WT_SIM_BIN" .
go build -tags coordination -o "$WT_ENGINE_BIN" .
cd "$site"
mix test test/work_tutor_web/controllers/coordination_test.exs --seed 412
