// raw-code (unified audit plan, amendment 2026-12-17): on every route of the route map and the extra flow routes, no
// visible text shows a refusal code as written, and no UpperCamel token stands in a refusal where a person's words
// should be (vqa-detect.js raw-code, which path-graph.mjs also runs after every interaction). First it checks that the
// codes vqa-detect.js knows are the catalog's: docs/refusal-reference.md, which cmd/gendocs writes from pkg/refusal (the
// MCP resource pacto://refusals reads the same catalog).
import fs from 'fs';
import path from 'path';
import * as ENV from './env.mjs';
import { scanRoutes, finish, shardOf } from './paths-lib.mjs';

const doc = fs.readFileSync(path.join(ENV.HERE, '..', '..', '..', '..', 'docs', 'refusal-reference.md'), 'utf8');
const cat = new Set([...doc.matchAll(/^\| `([A-Za-z0-9]+)`/gm)].map((m) => m[1]));
const det = new Set(fs.readFileSync(ENV.DET, 'utf8').match(/window\.__vqaCodes = new Set\('([^']*)'/)[1].split(' '));
const drift = [...[...cat].filter((c) => !det.has(c)).map((c) => `+${c}`), ...[...det].filter((c) => !cat.has(c)).map((c) => `-${c}`)];
if (drift.length) { console.log(`FAIL vqa-detect.js __vqaCodes drifted from docs/refusal-reference.md (${drift.length}: ${drift.slice(0, 8).join(' ')}): copy the catalog's codes in`); process.exit(1); }
const { findings, errs, routes } = await scanRoutes('raw-code');
for (const e of errs) console.log('FAIL ' + e);
if (errs.length) process.exit(1);
finish('raw-code', findings, `${routes} routes, ${cat.size} catalog codes`, shardOf()[0]);
