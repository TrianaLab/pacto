#!/bin/bash
# Serve the built demo on FN_PORT and run one crawler slice over it (make test-browser-functional FN_LEG=crawl).
# FN_SHARD=i/n is 1-based like Playwright's --shard; crawl.mjs takes SHARD=(i-1)/n.
set -euo pipefail
cd "$(dirname "$0")/.."
PORT=${FN_PORT:-8026}; S=${FN_SHARD:-1/1}
python3 e2e/serve.py "$PORT" ../../../examples/demo/dist > /tmp/functional-serve.log 2>&1 & SRV=$!
trap 'kill $SRV 2>/dev/null' EXIT
for _ in $(seq 100); do curl -sf -o /dev/null "http://127.0.0.1:$PORT/next.html" && break; sleep 0.2; done
BASE="http://127.0.0.1:$PORT/next.html?live=0" SHARD="$(( ${S%/*} - 1 ))/${S#*/}" P=${P:-4} node e2e-functional/crawl.mjs
