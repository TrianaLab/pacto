// path-graph's coverage over all of its parts (unified audit plan, amendment 2026-12-18: every edge of every flow, once per
// mode). An edge is a (mode, state signature × control) pair, the same on every part, so the parts that walk one family
// of flows in one mode (the Path to production seeds converge on one graph of about 3900 edges per mode) share its edges:
// each edge has one owner among them (owner()), which takes it before any edge it does not own, and the merge holds the
// union. Each part writes paths-edges-<i>of<n>.tsv (every edge it registered: mode, status, key); this file reads them all
// and fails on any part that wrote no record and, when every part ran (the merge queue, the nightly run), on any edge no
// part took. A pull request runs a sample of the parts (two or three of a family's eighteen): there it fails on an edge no
// part took that a part could not take (its replay lost the control, the walk crashed), and defers to the whole run an
// edge the parts only left at their deadline, which the family's other parts take.
// An edge no part took is re-dealt before the merge judges it: each part also writes paths-left-<i>of<n>.jsonl (every edge
// it left, with its seed and the path that first reached its state), and the re-deal job (ci.yml
// dashboard-functional-paths-redeal) walks the failing ones again (path-graph PG_REDEAL) and writes a record of its own
// (part 0). Owners are dealt over a family's parts, but a part reaches states its peers never do (its seed's own query, a
// write's outcome): 49 edges of run 52927098767 were seen by one part only, which left them at its deadline.
// Usage: node e2e-functional/paths-merge.mjs <dir of .tsv records> <the parts that ran, 1-based, comma separated>
//        node e2e-functional/paths-merge.mjs <dir> <parts> --left <out.jsonl>   the failing edges' re-deal entries
// No dependencies: CI runs it in the required aggregate with nothing installed.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

// a part's wall clock stops MARGIN seconds inside its job cap (run.sh JOB_TIMEOUT), and its watchdog writes the record GRACE
// seconds after that if the walk has not ended (a step that hung): the record is on disk before the cap kills the part,
// so the upload step after it always finds one (part 42 of run 52927098767 wrote its record 50 ms after the upload looked)
export const MARGIN = 300, GRACE = 120;

// FNV-1a, 32 bits: a key's hash, the same in every process
export const hash32 = (s) => { let h = 0x811c9dc5; for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 0x01000193); } return h >>> 0; };
// owner(key, peers): the one part of peers that takes the edge first; every key has exactly one, whatever order peers came in
export const owner = (key, peers) => { const ps = [...new Set(peers)].sort((a, b) => a - b); return ps[hash32(key) % ps.length]; };

// a part's record: a header line (the part and how many parts the whole run has), then mode, status and key, tab
// separated. The status is taken, late (left at the part's deadline), unvisited (left for any other reason) or owned
// (left in a state another PR owns: a counted finding of that part, never the merge's)
export const record = (part, of, edges) => [`# path-graph edges, part ${part} of ${of}`, ...edges.map(([m, st, k]) => `${m}\t${st}\t${k}`)].join('\n') + '\n';
export const parse = (text) => { const [, part, of] = (/^# path-graph edges, part (\d+) of (\d+)/.exec(text) || []).map(Number); return { part, of, edges: text.split('\n').filter((l) => l && !l.startsWith('#')).map((l) => { const [m, st, ...k] = l.split('\t'); return [m, st, k.join('\t')]; }) }; };

// merge(records, expected): the parts with no record, every edge no part took that fails (all of them when every part
// ran, else those a part could not take), and the count deferred to the whole run
export function merge(recs, expected) {
  const got = new Set(recs.map((r) => r.part)); const missing = expected.filter((p) => !got.has(p));
  const of = Math.max(0, ...recs.map((r) => r.of || 0)), whole = of > 0 && Array.from({ length: of }, (_, i) => i + 1).every((p) => expected.includes(p));
  const taken = new Set(), left = new Map(), lost = new Set();
  for (const r of recs) for (const [m, st, k] of r.edges) { const id = `${m} | ${k}`; if (st === 'taken') taken.add(id); else if (st === 'unvisited' || st === 'late') { if (!left.has(id)) left.set(id, r.part); if (st === 'unvisited') lost.add(id); } }
  const open = [...left].filter(([id]) => !taken.has(id)), fails = open.filter(([id]) => whole || lost.has(id));
  return { missing, unvisited: fails.map(([id, p]) => `${id} | left by part ${p}`).sort(), deferred: open.length - fails.length, whole, left: fails.map(([id]) => id).sort() };
}

// a left edge's re-deal entry (paths-left-*.jsonl): its mode and key, the seed and path that reach its state, its control
export const leftEntry = (e) => JSON.stringify({ m: e.m, k: e.k, seed: e.seed, sig: e.sig, hash: e.hash, path: e.path, a: e.a, paired: !!(e.paired || e.alike) });
// redeal(failing ids, entries): the entry of each failing edge, once, and the ids no part wrote an entry for (never re-dealt)
export function redeal(left, entries) {
  const by = new Map(); for (const x of entries) { const id = `${x.m} | ${x.k}`; if (!by.has(id)) by.set(id, x); }
  return { entries: left.filter((id) => by.has(id)).map((id) => by.get(id)), none: left.filter((id) => !by.has(id)) };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [dir, list = '', flag, out] = process.argv.slice(2);
  const files = fs.readdirSync(dir, { recursive: true }).filter((f) => /paths-edges-.*\.tsv$/.test(f));
  const recs = files.map((f) => parse(fs.readFileSync(path.join(dir, f), 'utf8')));
  const { missing, unvisited, deferred, whole, left } = merge(recs, list.split(',').filter(Boolean).map(Number));
  if (flag === '--left') {
    const entries = fs.readdirSync(dir, { recursive: true }).filter((f) => /paths-left-.*\.jsonl$/.test(f)).flatMap((f) => fs.readFileSync(path.join(dir, f), 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)));
    const r = redeal(left, entries); fs.writeFileSync(out, r.entries.map((x) => JSON.stringify(x)).join('\n') + (r.entries.length ? '\n' : ''));
    for (const id of r.none) console.log(`FAIL no re-deal entry for ${id}: its part wrote none, so nothing walks it again`);
    console.log(`path-graph re-deal: ${r.entries.length} of ${left.length} edges no part took, to walk again (${out})`);
    process.exit(0);
  }
  const n = recs.reduce((a, r) => a + r.edges.length, 0);
  for (const p of missing) console.log(`FAIL part ${p} wrote no edge record (it crashed or was cut off): its edges are unknown`);
  for (const u of unvisited.slice(0, 200)) console.log(`FAIL unvisited edge: ${u}`);
  if (deferred) console.log(`path-graph merge: ${deferred} edges the sampled parts only left at their deadline, for the whole run (the merge queue) to judge`);
  console.log(missing.length || unvisited.length ? `FAIL path-graph merge: ${unvisited.length} edges no part took, ${missing.length} parts with no record (coverage is whole at 0)` : `path-graph merge: ALL PASS · ${recs.length} parts${whole ? ' (the whole run)' : ' (a sample)'}, ${n} edge records, every edge taken by some part${deferred ? ` but ${deferred} deferred` : ''}`);
  process.exit(missing.length || unvisited.length ? 1 : 0);
}
