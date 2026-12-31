#!/bin/bash
# Serve the built demo on FN_PORT, run one crawler slice over it, the asymmetry report on its routes and, on slice 1, the orphan-route walk (make test-browser-functional FN_LEG=crawl).
# FN_SHARD=i/n is 1-based like Playwright's --shard; crawl.mjs takes SHARD=(i-1)/n.
set -euo pipefail
cd "$(dirname "$0")/.."
PORT=${FN_PORT:-8026}; S=${FN_SHARD:-1/1}
python3 e2e/serve.py "$PORT" ../../../examples/demo/dist > /tmp/functional-serve.log 2>&1 & SRV=$!
trap 'kill $SRV 2>/dev/null' EXIT
for _ in $(seq 100); do curl -sf -o /dev/null "http://127.0.0.1:$PORT/index.html" && break; sleep 0.2; done
# one time budget, as run.sh's jobs have (JOB_TIMEOUT seconds, then KILL 30 s later): crawl.mjs stops itself inside it and
# names what it left, so a heavy slice fails with its report inside the CI step's 35 minutes, never at the step's cap
# (31 minutes leaves the step its npm ci, demo build and Chromium install before the crawl, and the reports after it)
export JOB_TIMEOUT=${JOB_TIMEOUT:-1860}; CAP=; command -v timeout >/dev/null && CAP="timeout -k 30 $JOB_TIMEOUT"
C=0; BASE="http://127.0.0.1:$PORT/index.html?live=0" SHARD="$(( ${S%/*} - 1 ))/${S#*/}" P=${P:-4} $CAP node e2e-functional/crawl.mjs || C=$?
# every baseline/page asymmetry on this slice's routes is covered by a spec or a DEFECTS.md row
A=0; node e2e-functional/asym.mjs || A=$?
# the first slice also walks the links from Home: every routable area (#/stages/* included) is reachable by clicking
O=0; if [ "${S%/*}" = 1 ]; then BASE="http://127.0.0.1:$PORT/index.html?live=0" node e2e-functional/orphans.mjs || O=$?; fi
exit $(( C || A || O ))
