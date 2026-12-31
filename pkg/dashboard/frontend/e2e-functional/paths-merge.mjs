// path-graph's coverage over all of its parts (unified audit plan, amendment 2026-12-18: every edge of every flow, once per
// mode). An edge is a (mode, state signature × control) pair, the same on every part, so the parts that walk one family
// of flows in one mode (the Path to production seeds converge on one graph of about 3900 edges per mode) share its edges:
// each edge has one owner among them (owner()), which takes it before any edge it does not own, and the merge holds the
// union. Each part writes paths-edges-<i>of<n>.tsv (every edge it registered: mode, status, owner, key); this file reads
// them all and fails on any part that wrote no record and, when every part ran (the merge queue, the nightly run), on any
// edge no part took. A pull request runs a sample of the parts: there it fails on an edge no part took that its owner
// registered (the owner had it and left it), and defers to the whole run an edge whose owner did not run or never reached
// it (a seed's walk reaches a few hundred edges the other sampled seeds' walks never do).
// Usage: node e2e-functional/paths-merge.mjs <dir of .tsv records> <the parts that ran, 1-based, comma separated>
// No dependencies: CI runs it in the required aggregate with nothing installed.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

// FNV-1a, 32 bits: a key's hash, the same in every process
export const hash32 = (s) => { let h = 0x811c9dc5; for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 0x01000193); } return h >>> 0; };
// owner(key, peers): the one part of peers that takes the edge first; every key has exactly one, whatever order peers came in
export const owner = (key, peers) => { const ps = [...new Set(peers)].sort((a, b) => a - b); return ps[hash32(key) % ps.length]; };

// a part's record: a header line (the part and how many parts the whole run has), then mode, status (taken, unvisited, or
// owned: unvisited in a state another PR owns, a counted finding of that part), the edge's owner and key, tab separated
export const record = (part, of, edges) => [`# path-graph edges, part ${part} of ${of}`, ...edges.map(([m, st, o, k]) => `${m}\t${st}\t${o}\t${k}`)].join('\n') + '\n';
export const parse = (text) => { const [, part, of] = (/^# path-graph edges, part (\d+) of (\d+)/.exec(text) || []).map(Number); return { part, of, edges: text.split('\n').filter((l) => l && !l.startsWith('#')).map((l) => { const [m, st, o, ...k] = l.split('\t'); return [m, st, +o, k.join('\t')]; }) }; };

// merge(records, expected): the parts with no record, every edge no part took that fails (all of them when every part
// ran, else those whose owner registered them), and the count deferred to the whole run; owned-state edges are their
// part's counted findings, never the merge's
export function merge(recs, expected) {
  const got = new Set(recs.map((r) => r.part)); const missing = expected.filter((p) => !got.has(p));
  const of = Math.max(0, ...recs.map((r) => r.of || 0)), whole = expected.length >= of && Array.from({ length: of }, (_, i) => i + 1).every((p) => expected.includes(p));
  const taken = new Set(), left = new Map(), had = new Set();
  for (const r of recs) for (const [m, st, o, k] of r.edges) { const id = `${m} | ${k}`; if (o === r.part) had.add(id); if (st === 'taken') taken.add(id); else if (st === 'unvisited' && !left.has(id)) left.set(id, [r.part, o]); }
  const open = [...left].filter(([id]) => !taken.has(id)), fails = open.filter(([id]) => whole || had.has(id));
  return { missing, unvisited: fails.map(([id, [p, o]]) => `${id} | left by part ${p}, owner ${o}`).sort(), deferred: open.length - fails.length, whole };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [dir, list = ''] = process.argv.slice(2);
  const files = fs.readdirSync(dir, { recursive: true }).filter((f) => /paths-edges-.*\.tsv$/.test(f));
  const recs = files.map((f) => parse(fs.readFileSync(path.join(dir, f), 'utf8')));
  const { missing, unvisited, deferred, whole } = merge(recs, list.split(',').filter(Boolean).map(Number));
  const n = recs.reduce((a, r) => a + r.edges.length, 0);
  for (const p of missing) console.log(`FAIL part ${p} wrote no edge record (it crashed or was cut off): its edges are unknown`);
  for (const u of unvisited.slice(0, 200)) console.log(`FAIL unvisited edge: ${u}`);
  if (deferred) console.log(`path-graph merge: ${deferred} edges no sampled part took and whose owner did not run or never reached them, for the whole run (the merge queue) to judge`);
  console.log(missing.length || unvisited.length ? `FAIL path-graph merge: ${unvisited.length} edges no part took, ${missing.length} parts with no record (coverage is whole at 0)` : `path-graph merge: ALL PASS · ${recs.length} parts${whole ? ' (the whole run)' : ' (a sample)'}, ${n} edge records, every edge taken by some part${deferred ? ` but ${deferred} deferred` : ''}`);
  process.exit(missing.length || unvisited.length ? 1 : 0);
}
