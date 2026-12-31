// path-graph's coverage over all of its parts (unified audit plan, amendment 2026-12-18: every edge of every flow, once per
// mode). An edge is a (mode, state signature × control) pair, the same on every part, so the parts that walk one family
// of flows in one mode (the Path to production seeds converge on one graph of about 3900 edges per mode) share its edges:
// each edge has one owner among them (owner()), which takes it before any edge it does not own, and the merge holds the
// union. Each part writes paths-edges-<i>of<n>.tsv (every edge it registered: mode, status, key); this file reads them all
// and fails on any edge no part took, and on any part that wrote no record.
// Usage: node e2e-functional/paths-merge.mjs <dir of .tsv records> <the parts that ran, 1-based, comma separated>
// No dependencies: CI runs it in the required aggregate with nothing installed.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

// FNV-1a, 32 bits: a key's hash, the same in every process
export const hash32 = (s) => { let h = 0x811c9dc5; for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 0x01000193); } return h >>> 0; };
// owner(key, peers): the one part of peers that takes the edge first; every key has exactly one, whatever order peers came in
export const owner = (key, peers) => { const ps = [...new Set(peers)].sort((a, b) => a - b); return ps[hash32(key) % ps.length]; };

// a part's record: a header line, then mode, status (taken, unvisited, or owned: unvisited in a state another PR owns,
// a counted finding of that part) and key, tab separated
export const record = (part, edges) => [`# path-graph edges, part ${part}`, ...edges.map(([m, st, k]) => `${m}\t${st}\t${k}`)].join('\n') + '\n';
export const parse = (text) => { const part = +(/^# path-graph edges, part (\d+)/.exec(text) || [])[1]; return { part, edges: text.split('\n').filter((l) => l && !l.startsWith('#')).map((l) => { const [m, st, ...k] = l.split('\t'); return [m, st, k.join('\t')]; }) }; };

// merge(records, expected): the parts with no record, and every edge some part registered that none took (with the part
// that left it first); owned-state edges are their part's counted findings, never the merge's
export function merge(recs, expected) {
  const got = new Set(recs.map((r) => r.part)); const missing = expected.filter((p) => !got.has(p));
  const taken = new Set(), left = new Map();
  for (const r of recs) for (const [m, st, k] of r.edges) { const id = `${m} | ${k}`; if (st === 'taken') taken.add(id); else if (st === 'unvisited' && !left.has(id)) left.set(id, r.part); }
  return { missing, unvisited: [...left].filter(([id]) => !taken.has(id)).map(([id, p]) => `${id} | left by part ${p}`).sort() };
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const [dir, list = ''] = process.argv.slice(2);
  const files = fs.readdirSync(dir, { recursive: true }).filter((f) => /paths-edges-.*\.tsv$/.test(f));
  const recs = files.map((f) => parse(fs.readFileSync(path.join(dir, f), 'utf8')));
  const { missing, unvisited } = merge(recs, list.split(',').filter(Boolean).map(Number));
  const n = recs.reduce((a, r) => a + r.edges.length, 0);
  for (const p of missing) console.log(`FAIL part ${p} wrote no edge record (it crashed or was cut off): its edges are unknown`);
  for (const u of unvisited.slice(0, 200)) console.log(`FAIL unvisited edge: ${u}`);
  console.log(missing.length || unvisited.length ? `FAIL path-graph merge: ${unvisited.length} edges no part took, ${missing.length} parts with no record (coverage is whole at 0)` : `path-graph merge: ALL PASS · ${recs.length} parts, ${n} edge records, every edge taken by some part`);
  process.exit(missing.length || unvisited.length ? 1 : 0);
}
