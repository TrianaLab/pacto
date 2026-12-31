// Refresh controls-baseline.json from CI's crawl (the dashboard-functional-crawl-* artifacts of one run, unzipped under
// one directory): every route and width the crawl recorded takes the controls it exercised, keyed as asym.mjs keys them,
// so the baseline follows the intended changes of the pages. What the crawl could not confirm keeps its old entry, so it
// keeps failing until a fix or a known-defects.yaml entry covers it:
//   a control that could not be exercised or did nothing (its old entry, or none: then it fails as an extra too),
//   an editable field the page no longer draws under any button (the crawler's missing-field check reads the old entry).
// A route width no crawl file recorded whole (no file holds it, or its slice ran out of time and left it: a left record)
// keeps its old entries, and the refresh fails naming it: run 52898604318's slice 25 timed out, so revision@1440 kept a Fit
// and lens names the page had dropped, and every later crawl of it failed on them. PARTIAL=1 refreshes a sample on purpose
// (the stale route widths are still listed).
// Every other old control the page no longer draws is dropped and listed on stdout: read the list before committing it.
// A route whose address moved (route-map.yaml points it at another page) is another page: MOVED="<route id> ..." takes the
// crawl's controls whole for those routes, so the old page's fields are dropped (and listed) instead of kept as missing.
// Usage (from pkg/dashboard/frontend): [MOVED="compare"] [PARTIAL=1] node e2e-functional/baseline-from-ci.mjs <dir>
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
import * as yaml from 'js-yaml';
import { CHECK_KINDS } from './check-kinds.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const FILE = process.env.BASELINE || path.join(HERE, 'controls-baseline.json'); // BASELINE: another file (the test's copy)
const dir = process.argv[2];
if (!dir) { console.log('usage: node e2e-functional/baseline-from-ci.mjs <dir with crawl-real-*.json>'); process.exit(2); }
const MOVED = new Set((process.env.MOVED || '').split(/\s+/).filter(Boolean));
const files = []; const walk = (d) => { for (const e of fs.readdirSync(d, { withFileTypes: true })) { const p = path.join(d, e.name); if (e.isDirectory()) walk(p); else if (/^crawl-real-.*\.json$/.test(e.name)) files.push(p); } }; walk(dir);
if (!files.length) { console.log(`no crawl-real-*.json under ${dir}`); process.exit(1); }
const OLD = JSON.parse(fs.readFileSync(FILE, 'utf8'));
const REAL = {}; const LEFT = new Set();
for (const f of files) for (const x of JSON.parse(fs.readFileSync(f, 'utf8')).results || []) {
  if (x.kind === 'left') LEFT.add(`${x.route}@${x.vp}`);
  if (CHECK_KINDS.has(x.kind)) continue;
  const key = /a\.nu-t$/.test(x.sel || '') ? x.key.replace(/^link:/, 'link:# ') : x.key; // as asym.mjs keys a Needs-you row
  (REAL[`${x.route}@${x.vp}`] ||= {})[key] = x;
}
// one leaf label, or one of the two with a word the crawler took for the fleet's data (a *) where the other names it: the
// page's that folds a name the old one kept, or the old one's that folded a word the crawler no longer takes for a name
// (a query value, copy-lint.mjs hrefNames)
const fold = (a, b) => a.includes('*') && new RegExp('^' + a.replace(/[.+?^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '\\S+') + '$').test(b);
const sameLeaf = (real, old) => real === old || fold(real, old) || fold(old, real);
const NEW = { ...OLD }; const dropped = []; let kept = 0, added = 0;
for (const rk of LEFT) delete REAL[rk]; // a route width its slice left part of: the old entry stays whole, and is named below
for (const [rk, R] of Object.entries(REAL)) {
  const old = OLD[rk] || {}; const out = {};
  for (const [k, x] of Object.entries(R)) {
    const unsure = (x.err && !/vanished before it was exercised/.test(x.err)) || (!x.err && (!x.eff || x.eff === 'none'));
    if (unsure) { if (old[k]) { out[k] = old[k]; kept++; } continue; }
    // a control an earlier click replaced was never clicked: its old effect, or any
    const e = x.err ? { kind: x.kind, eff: old[k]?.eff ?? 'none' } : { kind: x.kind, eff: x.eff };
    if (x.opens) e.opens = x.opens;
    if (x.editable !== undefined) e.editable = x.editable;
    if (x.suggest !== undefined) e.suggest = x.suggest;
    if (!old[k]) added++;
    out[k] = e;
  }
  // asym.mjs skips an entity page's Chain blocks where the route's baseline has no published version row: so does this
  const chain = Object.keys(out).some((k) => /^button:[^>]*@[^>]*(published|imported) · /.test(k));
  if (!/^audit/.test(rk.split('@')[0]) && !chain) for (const [k, x] of Object.entries(R)) if (!/\bch-ghost\b/.test(x.sel || '') && /\bbutton\.ch-(blk|ref)\b/.test(x.sel || '')) delete out[k];
  for (const [k, v] of Object.entries(old)) {
    if (k in out) continue;
    // a dialog field is the same field whatever the button that opened it is called (crawl.mjs): kept only when no control
    // of the page has its label
    if (!MOVED.has(rk.split('@')[0]) && /^(text|select|slider|toggle)$/.test(v.kind) && v.editable && !Object.keys(R).some((rk2) => sameLeaf(rk2.split(' > ').pop(), k.split(' > ').pop()))) { out[k] = v; kept++; continue; }
    dropped.push(`${rk} ${k}`);
  }
  // the old order first, then what the page adds in the order the crawl met it: a refresh diffs as what changed
  NEW[rk] = Object.fromEntries([...Object.keys(old).filter((k) => k in out), ...Object.keys(out).filter((k) => !(k in old))].map((k) => [k, out[k]]));
}
for (const d of dropped) console.log(`dropped ${d}`);
const ROUTES = ['route-map.yaml', 'extra-routes.yaml'].flatMap((f) => yaml.load(fs.readFileSync(path.join(HERE, f), 'utf8')).routes);
const stale = ROUTES.flatMap((r) => [1440, 390].map((w) => `${r.id}@${w}`)).filter((rk) => !REAL[rk]);
for (const rk of stale) console.log(`${process.env.PARTIAL ? 'stale' : 'FAIL stale'} ${rk}: no crawl file recorded it whole (${LEFT.has(rk) ? 'its slice ran out of time' : 'no file holds it'}), so it keeps its old entries`);
console.log(`baseline: ${Object.keys(REAL).length} route widths from ${files.length} crawl files, ${added} controls added, ${dropped.length} dropped, ${kept} kept for a finding`);
if (stale.length && !process.env.PARTIAL) { console.log('FAIL baseline: not written while a route width is stale (PARTIAL=1 writes a sample on purpose)'); process.exit(1); }
fs.writeFileSync(FILE, JSON.stringify(NEW, null, 1) + '\n');
