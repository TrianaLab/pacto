#!/bin/bash
# The dashboard's detector suite (#600) over the built demo: layout detectors, axe, sweeps, the route landmarks and the
# per-area behaviour jobs, sharded, with a summary table and an exit code. Every path is relative to this directory.
# Usage: BASE=http://127.0.0.1:4611/index.html?live=0 SERVE=<dir> bash e2e-functional/run.sh   full suite (P=2 jobs at a time)
#        FAST=1 ...                     same jobs, vqa matrix at 390 and 1440 only (iteration tier)
#        ONLY="prod-vqa src-test" ...   just those jobs (a name also selects its shards: ONLY=open-states)
#        JOB_SHARD=i/n ...              the i-th of n shards (1-based): jobs dealt by their recorded times (job-times), so no shard
#                                       outruns its step
#        DEAL=n ...                     print every job's shard of n and its recorded seconds (shard name seconds), run nothing
#        SUMMARY_DIR=<ART>/ra.XXXX ...  re-print the summary of a finished (or interrupted) run without running anything
# Environment (read by env.mjs in every job):
#   BASE   the page under test with its query; its host and port must be SERVE's server (PW_SUITE_PORT, default 4611)
#   SERVE  a directory: served by ../e2e/serve.py on PW_SUITE_PORT for the run, and answered from memory for .html (serve-mem.mjs)
#   SRC    the page source for the source-class jobs (default SERVE + BASE's path; a directory is read as one text)
#   ORG    passed through to every job that does not set its own (the org= fixture profile)
#   ART    screenshots, findings, per-job output and job timings (default e2e-functional/.out, gitignored)
# A job FAILS when it exits non-zero or prints a FAIL line. The run ends with a table: job, seconds, PASS/FAIL, first finding.
# Exit code: 0 only when every job passes. jobs.yaml classifies each job (generic, data-bound, source).
# the whole script is one function, parsed before it runs, so editing this file during a run cannot corrupt that run
main() {
# SERVE is relative to where run.sh was started (the Makefile and the plan pass ../../../examples/demo/dist from frontend/)
[ -n "$SERVE" ] && { SERVE=$(cd "$SERVE" && pwd) || exit 2; }
HERE=$(cd "$(dirname "$0")" && pwd); cd "$HERE" || exit 2
export ART=${ART:-$HERE/.out}; mkdir -p "$ART"
export PW_SUITE_PORT=${PW_SUITE_PORT:-4611}
export BASE=${BASE:-http://127.0.0.1:$PW_SUITE_PORT/index.html?live=0}
export SERVE
if [ -z "$SRC" ] && [ -n "$SERVE" ]; then p=${BASE#*://}; p=${p#*/}; p=${p%%\?*}; p=${p%%#*}; SRC=$SERVE/$p; fi
export SRC ORG
KEEP=; SRV=
if [ -n "$SUMMARY_DIR" ]; then D=$SUMMARY_DIR; T0=$(stat -f %B "$D" 2>/dev/null || stat -c %W "$D"); KEEP=1; else
P=${P:-2}; D=$(mktemp -d "$ART/ra.XXXX"); T0=$(date +%s)
# the server for the run (a thread per request with a deep backlog, see ../e2e/serve.py); stopped when the run ends
if [ -n "$SERVE" ]; then
  python3 ../e2e/serve.py "$PW_SUITE_PORT" "$SERVE" > "$D/serve.log" 2>&1 & SRV=$!
  trap 'kill $SRV 2>/dev/null' EXIT
  for _ in $(seq 50); do curl -sf -o /dev/null "http://127.0.0.1:$PW_SUITE_PORT/" && break; sleep 0.2; done
fi
# the code-button fast fail runs once: in a full run, or in the first of the CI shards
CB=; JS=${JOB_SHARD:-1/1}; [ -z "$ONLY" ] && [ "${JS%/*}" = 1 ] && CB=1
[ -n "$DEAL" ] && CB=
[ -n "$CB" ] && c=$(node code-btn.mjs | tail -1); [ -n "$CB" ] && { echo "code: $c"; case "$c" in *"ALL PASS"*) ;; *) echo "FAIL FAST: code-btn"; echo ALLDONE; exit 1;; esac; }
J=()
# t NAME CMD...: run a test, keep its full output for the summary, print its last line, pass its exit code through
for o in large flat; do for r in delivery environments ladder; do J+=("vqa-$o-$r|ORG=$o R=$r OUT=\$ART/vqa-$o-$r.json t 'vqa $o $r' node vqa.mjs"); done; done
# the full matrix in two jobs by route halves: one browser, one context per width x theme, VQA_P contexts at a time (default 8)
VW="320,375,390,768,1024,1280,1440,1920"; [ -n "$FAST" ] && VW="390,1280,1440" # FAST=1: the vqa matrix at 390, 1280 and 1440 only, no collapsed-sidebar pass (iteration tier; the full run is the gate)
for k in 0 1; do J+=("vqa-full-$k|SHARD=$k/2 P=${VQA_P:-8} W=$VW OUT=\$ART/vqa-full-$k.json t 'vqa default full $k/2 W=$VW' node vqa.mjs"); done
[ -z "$FAST" ] && J+=("vqa-navc|NAVC=c W=1024,1280,1440 LONG=0 OUT=\$ART/vqa-navc.json t 'vqa collapsed sidebar' node vqa.mjs")
for o in "" large flat; do J+=("dlv-axe$o|ORG=$o t 'axe org=$o' node dlv-axe.mjs"); J+=("dlv-act$o|ORG=$o t 'act org=$o' node dlv-act.mjs"); J+=("sweep-dlv$o|echo 'sweep-dlv org=$o:'; ORG=$o node sweep-dlv.mjs 60 2>&1 | grep -A3 '^clicks'"); done
J+=("landmarks|t landmarks node landmarks.mjs") # every route-map.yaml entry: headings, fold, relations and actions
for k in 0 1 2 3; do J+=("domain-model-test-$k|SHARD=$k/4 t 'domain-model-test $k/4' node domain-model-test.mjs"); done # 20 minutes in one job ran past a CI shard's budget
for t in dlv-large dlv-prov dlv-ladder axe-new del-test state-keep cat-test cv-test nav-test code-test claim-test src-test pe-test prod-vqa wizard-walk deadclick-test labels-test gpfed-test show-test r8-test audit-test gates-test gate-on-line topbar-layer-test ops-test schema-test prod-test dialog-keys create-flow-test cost-test schema-mirror audit-src-test aud-section-test; do J+=("$t|t $t node $t.mjs"); done
# the path-coverage detectors (unified audit plan, amendment 2026-12-17: every path is covered), next to wizard-walk: every
# choice of every flow, every entry point of every goal, raw refusal codes and dead-end notices; expected red until the fix
# batch (known-defects.yaml jobs:)
# path-graph walks every edge of every flow in its own CI leg (FN_LEG=paths, one part a job): PG_PARTS=n adds its n parts
[ -n "$PG_PARTS" ] && for k in $(seq 0 $((PG_PARTS - 1))); do J+=("path-graph-$k|SHARD=$k/$PG_PARTS t 'path-graph $((k + 1))/$PG_PARTS' node path-graph.mjs"); done
# the behavioural divergence detector (unified audit round 16) in its own CI leg (FN_LEG=facts, one part a job): FD_PARTS=n
# adds its n parts, each two fixture-persona combos over every route; no baseline, every violation fails
[ -n "$FD_PARTS" ] && for k in $(seq 0 $((FD_PARTS - 1))); do J+=("fact-divergence-$k|SHARD=$k/$FD_PARTS t 'fact-divergence $((k + 1))/$FD_PARTS' node fact-divergence.mjs"); done
for t in goal-divergence raw-code dead-end disabled-why duplicate-control one-home; do J+=("$t|t $t node $t.mjs"); done
# the text diet (2026-12-29): word budgets per row, card, chip, caption and route, no sentence restating the page, no
# absolute stamp outside a tooltip or a history table; four fixtures at two widths in two parts; every finding fails
for k in 0 1; do J+=("text-budget-$k|SHARD=$k/2 t 'text-budget $k/2' node text-budget.mjs"); done
# the layout detectors (visual direction A, maintainer feedback 7, 8 and 10 of 2026-12-17, and the tab-title rule): the
# space between neighbours, the rhythm of a list's siblings, focus rings, labels a drawing covers and the tab title;
# expected red until the preview-1 fix batch (known-defects.yaml jobs:)
for c in too-close list-rhythm focus-ring-overlap; do for k in 0 1; do J+=("$c-$k|SHARD=$k/2 CAT=$c t '$c $k/2' node layout-cats.mjs"); done; done
for k in 0 1; do J+=("dead-column-$k|SHARD=$k/2 CAT=dead-column t 'dead-column $k/2' node layout-cats.mjs"); done # no column ends far above the one beside it, at 1280, 1440 and 1920 (maintainer finding 2026-12-26) # two parts each: 95 routes at three widths ran 13 minutes in one
for k in $(seq 0 11); do J+=("overflow-$k|SHARD=$k/12 CAT=overflow t 'overflow $k/12' node layout-cats.mjs"); done # no text outside the box it is seen in, no identifier broken inside itself, four fixtures, folds and menus open, at 1280, 1440 and 390 (maintainer finding 2026-12-29); twelve parts, six ran past half an hour each beside the rest of a detectors shard
for k in $(seq 0 7); do J+=("raw-id-$k|SHARD=$k/8 t 'raw-id $k/8' node raw-id.mjs"); done # no raw form on any route, a digest only in kit/Identifier, four fixtures, folds and menus open (maintainer finding 2026-12-29)
for k in 0 1 2 3; do J+=("label-occlusion-$k|SHARD=$k/4 t 'label-occlusion $k/4' node label-occlusion.mjs"); done # four parts: every route with a drawing at three widths ran 29 minutes in one; the self-checks run in the first
J+=("tab-title|t tab-title node tab-title.mjs")
for w in 1440 390; do J+=("create-flow-$w|W=$w t 'create-flow $w' node create-flow.mjs"); done
for w in 1440 390; do J+=("zoom-in-viewport-$w|W=$w t 'zoom-in-viewport $w' node zoom-in-viewport.mjs"); done
for k in 0 1 2 3; do J+=("no-remount-on-live-tick-$k|SHARD=$k/4 t 'no-remount-on-live-tick $k/4' node no-remount-on-live-tick.mjs"); done # a live tick never remounts an open zoom, panel or popover; the self-check runs in the first part
J+=("dlv-gate-layout|t dlv-gate-layout node dlv-gate-layout.mjs") # nothing overlaps on the Delivery map at 1, 4 and 40 ladders, after moves, reloads and Back/Forward
J+=("r4-facts-figs|t r4-facts-figs node r4-facts-figs.mjs") # one figure, one value per scope on every route; the badge never follows the page (W12 W08 W11)
J+=("r4-act-viewonly|t r4-act-viewonly node r4-act-viewonly.mjs") # signed in as Val (view only), no enabled primary write control on any route (W03 RC02)
for k in 0 1; do J+=("r4-build-labels-$k|SHARD=$k/2 t 'r4-build-labels $k/2' node r4-build-labels.mjs"); done # no zero-wide drawing label, no version split across lines, no unpaged list over 50 rows (W31 RC39)
J+=("gate-dup|t gate-dup node gate-dup.mjs") # one gate type per promotion step; picker and create flow enforce it
J+=("offcard-layout|t offcard-layout node offcard-layout.mjs") # an offering card keeps its text inside, with ellipses and squares
J+=("theme-repaint|t theme-repaint node theme-repaint.mjs") # a theme switch repaints every drawing (canvas pixels, SVG fills and strokes) without a reload
for k in 0 1; do J+=("dead-button-$k|SHARD=$k/2 t 'dead-button $k/2' node dead-button.mjs"); done
for k in 0 1 2 3; do J+=("open-states-$k|SHARD=$k/4 t 'open-states $k/4' node open-states.mjs"); done
for k in 0 1 2 3; do J+=("popover-layout-$k|SHARD=$k/4 t 'popover-layout $k/4' node popover-layout.mjs"); done # every menu, dropdown and popover at 390, 1280 and 1440 in light and dark: no text overlaps, is clipped or leaves its row (maintainer finding 2026-12-24)
for c in dark1440 light390 light1440; do J+=("route-rules-$c|COMBO=$c t 'route-rules $c' node route-rules.mjs"); done
for t in dd-test set-test v6 disc verify; do J+=("$t-scan|echo '== $t'; o=\$(node $t.mjs 2>&1); rc=\$?; printf '%s\\n' \"\$o\" > \"\$FULL\"; printf '%s\\n' \"\$o\" | grep -iE 'FAIL|false|BAD|HSCROLL|axe=\[[^]]|native selects visible: [1-9]|dropdowns checked' | grep -v 'FAILS: none' | head -5 || true; exit \$rc"); done
J+=("sweep|echo 'main sweep:'; node sweep.mjs 2>&1 | grep -A3 '^clicks'")
J+=("sweep-navc|echo 'main sweep, collapsed sidebar:'; NAVC=c node sweep.mjs 40 2>&1 | grep -A3 '^clicks'")
J+=("ax-names|t ax-names python3 axscan.py")
J+=("ax-codes|t ax-codes python3 ax-codes.py")
J+=("cohesion|t cohesion python3 cohesion-test.py")
J+=("ovm|echo '== ovm'; node ovm-test.mjs")
J+=("taint|t taint node taint.mjs") # API strings never become markup
J+=("csp-next|t csp-next node csp-next.mjs") # no Content-Security-Policy violation on any route
J+=("bench|t bench node bench.mjs") # the 2D fleet map draws within its p95 budget (window.__perf.bench)
# every job runs under one cap (JOB_TIMEOUT seconds, then KILL 30 s later), so a job that hangs fails by name and never
# holds its lane until the step's own timeout (where every job queued behind it went unrun and unreported). The cap is the
# one time budget: a job with a wall clock of its own (path-graph's part deadline) reads it from JOB_TIMEOUT and stops
# before it, so a deadline above the cap can never kill a part that would have reported (ten paths parts, run 52817273358)
export JOB_TIMEOUT=${JOB_TIMEOUT:-2400}; JOBCAP=; command -v timeout >/dev/null && JOBCAP="timeout -k 30 $JOB_TIMEOUT"
# the shards are dealt by time, never by position: the longest job first, each to the shard with the least time so far,
# from the seconds each job took on CI (job-times, written by job-times.mjs from a run's detector artifacts, which upload
# on every run; tests/ciselect fails a job with no recorded time, so the 120 s here only keeps a local run going). Dealt every n-th job, one detectors shard drew 60 minutes of passing jobs and ran out of its step's 65 (run 52817273358)
deal() { for j in "${J[@]}"; do printf '%s\n' "${j%%|*}"; done | awk -v of="$1" 'FNR==NR { if ($0 !~ /^#/ && NF == 2) t[$1] = $2; next }
  { n[++N] = $1 } END { for (i = 1; i <= N; i++) { s[i] = (n[i] in t) ? t[n[i]] : 120; done[i] = 0 }
    for (r = 1; r <= N; r++) { b = 0; for (i = 1; i <= N; i++) if (!done[i] && (!b || s[i] + 0 > s[b] + 0)) b = i; done[b] = 1
      w = 1; for (k = 2; k <= of; k++) if (load[k] < load[w]) w = k; load[w] += s[b]; print w, n[b], s[b] } }' job-times -; }
[ -n "$DEAL" ] && { deal "$DEAL"; rmdir "$D"; exit 0; }
MINE=; [ -n "$JOB_SHARD" ] && MINE=" $(deal "${JOB_SHARD#*/}" | awk -v me="${JOB_SHARD%/*}" '$1 == me { printf "%s ", $2 }')"
i=0; for j in "${J[@]}"; do n=${j%%|*}; cmd=${j#*|}
  if [ -n "$ONLY" ]; then hit=; for w in $ONLY; do case "$n" in "$w"|"$w"-*|"$w"[a-z]*) hit=1;; esac; done; [ -z "$hit" ] && continue; fi
  [ -n "$JOB_SHARD" ] && case "$MINE" in *" $n "*) ;; *) continue;; esac
  printf -v k '%03d' $i
  cat > "$D/$k.$n.sh" <<EOF
cd "$HERE"; unset P; export FULL=$D/$k.$n.full; s=\$(date +%s) # P is the runner's job count; a job's own page parallelism keeps its default
t() { local name=\$1; shift; local o; "\$@" > "\$FULL" 2>&1; local rc=\$?; o=\$(cat "\$FULL"); echo "\$name: \$(printf '%s\n' "\$o" | grep -v '^[[:space:]]*\$' | tail -1)"; return \$rc; }
set -o pipefail; ( $cmd ) > $D/$k.$n.out 2>&1; rc=\$?
[ \$rc -ne 0 ] && echo "FAIL job $n exited non-zero" >> $D/$k.$n.out
echo "  [$n \$(( \$(date +%s)-s ))s]" >> $D/$k.$n.out; echo "$n \$(( \$(date +%s)-s )) \$rc" > $D/$k.$n.meta
EOF
  i=$((i+1)); done
# longest first (seconds from the last full run, kept in ART/run-times), so the slowest job never starts last
for f in "$D"/*.sh; do n=$(basename "$f" .sh); n=${n#*.}; [ "$n" = bench ] && continue; echo "$(grep -m1 "^$n " "$ART/run-times" 2>/dev/null | cut -d' ' -f2 || echo 0) $f"; done | sort -rn | cut -d' ' -f2 | xargs -P "$P" -n1 $JOBCAP bash
# a job the cap stopped wrote no .meta: it fails with the time it took and the last line it wrote (t writes FULL as it
# goes), and the jobs queued behind it ran (a layout-cats part that hung held its lane for the step's 65 minutes)
for f in "$D"/*.sh; do b=${f%.sh}; n=$(basename "$b"); n=${n#*.}; [ "$n" = bench ] || [ -e "$b.meta" ] || [ ! -e "$b.out" ] && continue
  echo "FAIL job $n timed out after ${JOB_TIMEOUT}s: $(grep -v '^[[:space:]]*$' "$b.full" 2>/dev/null | tail -1)" >> "$b.out"; echo "$n $JOB_TIMEOUT 124" > "$b.meta"; done
# the bench measures frame times: it runs last and alone, so no other job's browser shares the machine with it
for f in "$D"/*.bench.sh; do [ -e "$f" ] && bash "$f"; done
fi
[ -z "$ONLY$KEEP" ] && cat "$D"/*.meta | cut -d' ' -f1,2 > "$ART/run-times.new" && mv "$ART/run-times.new" "$ART/run-times"
cat "$D"/*.out
echo; printf '%-24s %6s  %-4s  %s\n' JOB SECS RES 'FIRST FINDING'; nf=0
for m in "$D"/*.meta; do read -r n s rc < "$m"; b=${m%.meta}; f=$b.full; [ -s "$f" ] || f=$b.out
  if [ "$rc" -ne 0 ] || grep -E 'FAIL' "$b.out" | grep -vqE 'FAILS: none|exited non-zero$' ; then res=FAIL; nf=$((nf+1))
    first=$(grep -v '^[[:space:]]*$' "$f" | grep -vE '^(ok |  \[|done [0-9]|node:internal|Node\.js v|[[:space:]]+(\^|at |triggerUncaught))|ALL PASS|^(main sweep|== )' | head -1 | cut -c1-110)
  else res=PASS; first=; fi
  printf '%-24s %6s  %-4s  %s\n' "$n" "$s" "$res" "$first"; done
echo "total $(( $(date +%s)-T0 ))s, $nf failing job(s)$([ -n "$KEEP" ] && echo ' (re-printed; total is time since the run started)')"
# keep every job's full output (ART/last) for the findings report
[ -z "$ONLY" ] && { rm -rf "$ART/last"; mkdir -p "$ART/last"; for f in "$D"/*.full "$D"/*.out "$D"/*.meta; do [ -e "$f" ] || continue; b=$(basename "$f"); cp "$f" "$ART/last/${b#*.}"; done; } # .meta: the job times job-times is refreshed from
[ -z "$KEEP" ] && rm -rf "$D"; echo ALLDONE; [ $nf -eq 0 ]
}
main "$@"; exit $?
