// One followers figure (maintainer, 2026-12-31): who follows a ladder is the served ladders.followers (pkg/facts, by the
// rule LadderInUse counts with: fleet.LadderFollowers). "Who follows it" once drew ladders.services, the services with a
// Stage on the ladder's environments, beside a refusal that named the ones its rules place on it. A source that words a
// figure as following reads that key; fact-divergence rule 8 (WORDED) holds the rendered pages to the same.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(svelte|ts)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const KEY = /\b(?:fact|figAttrs|factAttrs)\(\s*'([\w.]+)'/g;
// each fact key a line reads within 80 characters of words of following (the heading or sentence it stands in), other
// than ladders.followers, each once
export const worded = (src: string): string[] => [...new Set(src.split('\n').flatMap((l) => [...l.matchAll(KEY)].filter((m) => /\bfollow(s|ers?)?\b/i.test(l.slice(Math.max(0, m.index! - 80), m.index! + 80))).map((m) => m[1])))].filter((k) => k !== 'ladders.followers');

it('the rule itself: the panel as it was fails, reading ladders.followers passes', () => {
  expect(worded("  // R17-01: who follows a ladder is the served ladders.services\n  const LS = $derived(fact('ladders.services', { object: id }));\n  <h4>Who follows it</h4> <FactFig f={fact('ladders.services', { object: id })} />")).toEqual(['ladders.services']);
  expect(worded("  <h4>Who follows it</h4> <FactFig f={fact('ladders.followers', { object: id })} />")).toEqual([]);
});

it('every figure worded as following reads ladders.followers, and the Stage proxy is gone', () => {
  const files = walk(APP);
  const bad = files.flatMap((f) => worded(readFileSync(f, 'utf8')).map((k) => `${relative(APP, f)}: ${k}`));
  expect(bad, 'who follows a ladder is ladders.followers').toEqual([]);
  expect(files.filter((f) => readFileSync(f, 'utf8').includes("'ladders.services'")).map((f) => relative(APP, f))).toEqual([]);
  // the drawings that say who follows (the ladder panel, Build path, the map review and the scene) read it: found by
  // the code, never named (an arch test excuses or pins no file by its path)
  expect(files.filter((f) => readFileSync(f, 'utf8').includes("fact('ladders.followers'")).length).toBeGreaterThanOrEqual(4);
});
