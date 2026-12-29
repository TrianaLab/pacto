// The dashboard column of the capability-by-surface matrix (product review #706, B4): the Build doors and goals read the
// one task registry (pkg/tasks, mirrored in tasks.json). A task that starts behind a door has a Build goal on that door
// whose address a page answers, every Build goal names a task, and a goal's label is its task's name, or
// pkg/tasks/testdata/gaps.yaml names the hole with the workstream that fills it (internal/cli TestCapabilityBySurface
// holds the CLI, MCP and docs columns over the same file).
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { load } from 'js-yaml';
import TASKS from '../../lib/generated/tasks.json' with { type: 'json' };
import { BUILD_DOORS, BUILD_GOALS } from './vocab.ts';
import { CF_GOALS } from '../data/api/arrives.ts';
import { route } from '../router.ts';

type Gap = { task?: string; goal?: string; surface: string; owner: string; why: string };
const gaps = (load(readFileSync(join(__dirname, '../../../../../tasks/testdata/gaps.yaml'), 'utf8')) as Gap[]).filter((g) => g.surface.startsWith('dashboard'));
const key = (surface: string, what: string) => `${surface}: ${what}`;

it('every Build door reads its title and line from the task registry', () => {
  expect(BUILD_DOORS.map((d) => [d.id, d.t, d.says])).toEqual(TASKS.doors.map((d) => [d.id, d.title, d.says]));
});

// a trail part, back link or origin is a [label, address] pair: one that names a door by hand keeps the old title when
// the glossary renames it, so every such pair reads kit/doors.ts DOOR_TITLE
it('names a Build door beside an address only through DOOR_TITLE', () => {
  const src = join(__dirname, '../..');
  const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const pair = new RegExp(`['"\`](${TASKS.doors.map((d) => esc(d.title)).join('|')})['"\`]\\s*,\\s*['"\`]#/`);
  for (const d of TASKS.doors) expect(pair.test(`['${d.title}', '#/build']`), `the detector catches ${d.title} written by hand`).toBe(true);
  const hits: string[] = [];
  for (const f of readdirSync(src, { recursive: true }) as string[]) {
    if (!/\.(ts|svelte)$/.test(f) || /\.test\.ts$|testkit|generated/.test(f)) continue;
    readFileSync(join(src, f), 'utf8').split('\n').forEach((l, i) => { if (pair.test(l)) hits.push(`${f}:${i + 1}`); });
  }
  expect(hits).toEqual([]);
});

it('every task behind a door has a Build goal there, every goal names a task and its label is the task name, or a gap names the hole', () => {
  const holes = new Map<string, string>();
  for (const t of TASKS.tasks) {
    const g = BUILD_GOALS[t.goal ?? ''];
    expect(g, `${t.name}: goal ${t.goal}`).toBeDefined();
    expect(g![0], `${t.name}: its goal ${t.goal} sits behind the ${g![0]} door, the registry says ${t.door}`).toBe(t.door);
    expect(route(g![1]).kind, `${t.name}: ${g![1]} is no page`).not.toBe('missing');
    const label = CF_GOALS.find(([id]) => id === t.goal)?.[1];
    if (label !== t.name) holes.set(key('dashboard-label', t.name), `Build says ${label}`);
  }
  for (const goal of Object.keys(BUILD_GOALS)) {
    if (!TASKS.tasks.some((t) => t.goal === goal)) holes.set(key('dashboard', goal), 'no task of the registry starts here');
  }
  const listed = new Set(gaps.map((g) => key(g.surface, g.task ?? g.goal ?? '')));
  expect([...holes.keys()].filter((k) => !listed.has(k)).map((k) => `${k} (${holes.get(k)})`), 'holes gaps.yaml does not name').toEqual([]);
  expect([...listed].filter((k) => !holes.has(k)), 'stale gaps: the dashboard does them now').toEqual([]);
  for (const g of gaps) expect(g.owner, key(g.surface, g.task ?? g.goal ?? '')).toMatch(/^(W([1-9]|1[0-3])|rule)$/);
});
