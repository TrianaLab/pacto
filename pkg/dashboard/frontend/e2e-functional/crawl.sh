#!/bin/bash
# Serve the built demo on FN_PORT, run one crawler slice over it, the asymmetry report on its routes and, on slice 1, the orphan-route walk (make test-browser-functional FN_LEG=crawl).
# FN_SHARD=i/n is 1-based like Playwright's --shard; crawl.mjs takes SHARD=(i-1)/n.
set -euo pipefail
cd "$(dirname "$0")/.."
PORT=${FN_PORT:-8026}; S=${FN_SHARD:-1/1}
python3 e2e/serve.py "$PORT" ../../../examples/demo/dist > /tmp/functional-serve.log 2>&1 & SRV=$!
trap 'kill $SRV 2>/dev/null' EXIT
for _ in $(seq 100); do curl -sf -o /dev/null "http://127.0.0.1:$PORT/index.html" && break; sleep 0.2; done
C=0; BASE="http://127.0.0.1:$PORT/index.html?live=0" SHARD="$(( ${S%/*} - 1 ))/${S#*/}" P=${P:-4} node e2e-functional/crawl.mjs || C=$?
# every baseline/page asymmetry on this slice's routes is covered by a spec or a DEFECTS.md row
A=0; node e2e-functional/asym.mjs || A=$?
# the first slice also walks the links from Home: every routable area (#/stages/* included) is reachable by clicking
O=0; if [ "${S%/*}" = 1 ]; then BASE="http://127.0.0.1:$PORT/index.html?live=0" node e2e-functional/orphans.mjs || O=$?; fi
exit $(( C || A || O ))
