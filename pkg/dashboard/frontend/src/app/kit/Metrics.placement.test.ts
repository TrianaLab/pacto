// R4-10 (RC13): the per-view Metrics strip sits in one place on every object page: directly before the object's Audit log
// section, its twin, so a person finds the figures and the records behind them together whatever object they open.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const VIEWS = join(__dirname, '../views');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
// the platform's own strip (Build) is about no one object, so it has no Audit section of its own
const NO_OBJECT = new Set(['arrives/ViewBuild.svelte']);

it('every object page draws its Metrics strip directly before its Audit log section', () => {
  const bad: string[] = [];
  for (const f of files(VIEWS)) {
    const rel = relative(VIEWS, f), s = readFileSync(f, 'utf8');
    for (const m of s.matchAll(/<Metrics\b[^>]*\/>\s*/g)) {
      if (NO_OBJECT.has(rel)) continue;
      if (!s.slice(m.index! + m[0].length).startsWith('<AuditSection')) bad.push(rel);
    }
  }
  expect(bad).toEqual([]);
});
