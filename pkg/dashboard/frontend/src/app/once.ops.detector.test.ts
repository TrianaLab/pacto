// R10-26 (RC63): each registered operation renders once per object, beside its trigger: a page never draws a second control
// for the same operation ("Back up now" twice on a data box). This walks every component and counts, per operation of the
// registry (data/stageOps.ts DAY2), the controls (an Act or a button) whose label is the operation's; more than one in one
// file fails.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { DAY2 } from './data/stageOps.ts';

const APP = __dirname;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : f.endsWith('.svelte') ? [p] : []; });
const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
it('no component draws two controls for one operation', () => {
  const bad = files(APP).flatMap((f) => {
    const s = readFileSync(f, 'utf8');
    return DAY2.flatMap(([id, label]) => { const n = (s.match(new RegExp(`>${esc(label)}…?</(?:Act|button)>`, 'g')) ?? []).length; return n > 1 ? [`${relative(APP, f)}: ${id} ${n}`] : []; });
  });
  expect(bad).toEqual([]);
  expect('<Act>Back up now</Act> x <button>Back up now</button>'.match(/>Back up now…?<\/(?:Act|button)>/g)?.length).toBe(2);
});
