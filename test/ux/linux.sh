#!/bin/sh
# From the CLI checkout. Only test inputs are mounted. No outside network.
set -eu
archive="worktutor-$(node -p 'require("./package.json").version').tgz"
docker run --rm --network none --user node --read-only --tmpfs /tmp:exec,mode=1777 \
  -v "$PWD/$archive:/check/$archive:ro" -v "$PWD/package.json:/check/package.json:ro" \
  -v "$PWD/test/ux:/check/test/ux:ro" -v "$PWD/examples:/check/examples:ro" \
  -w /check node:22-alpine node test/ux/cold.cjs
