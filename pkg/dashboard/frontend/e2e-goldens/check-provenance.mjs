#!/usr/bin/env node
// The UI goldens' provenance (redesign spec 6.5). Fails when:
//   - a commit of this branch (BASE..HEAD, merges aside) that is not the CI bot's changes a file under __goldens__,
//     so a laptop-made golden never lands: goldens come only from the goldens-refresh workflow;
//   - states.json drops a state of the base branch without adding a replacement (the golden set only grows).
// BASE is the base branch ref (default origin/main). Run from anywhere: paths resolve from this file.
// ponytail: docs/assets/screenshots and controls-baseline.json join the bot-only list once goldens-refresh renders them.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const BOT = 'github-actions[bot]';
const BASE = process.env.BASE || 'origin/main';
const git = (...a) => execFileSync('git', a, { cwd: HERE, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim();
const root = git('rev-parse', '--show-toplevel');
const rel = (p) => path.relative(root, path.join(HERE, p));

const bad = [];
const log = git('log', '--no-merges', '--format=%h%x09%an', `${BASE}..HEAD`, '--', rel('__goldens__'));
for (const line of log ? log.split('\n') : []) {
  const [sha, author] = line.split('\t');
  if (author !== BOT) bad.push(`${sha} by ${author} changes ${rel('__goldens__')}: only the goldens-refresh workflow writes a golden (label the pull request refresh-goldens)`);
}

const cur = JSON.parse(readFileSync(path.join(HERE, 'states.json'), 'utf8')).states;
let base = [];
try { base = JSON.parse(git('show', `${BASE}:${rel('states.json')}`)).states; } catch { /* the base has no golden set yet */ }
const removed = base.filter((s) => !cur.includes(s));
const added = cur.filter((s) => !base.includes(s));
if (removed.length > added.length) bad.push(`states.json drops ${removed.join(', ')} with no replacement: the golden set only grows`);

if (bad.length) { for (const b of bad) console.log(`FAIL ${b}`); process.exit(1); }
console.log(`goldens provenance: ${cur.length} states, every golden from ${BOT}`);
