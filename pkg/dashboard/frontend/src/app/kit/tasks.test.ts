// The dashboard column of the capability-by-surface matrix (product review #706, B4): the Build doors and goals read the
// one task registry (pkg/tasks, mirrored in doors.json, door-lines.json and tasks.json). A task that starts behind a door has a Build goal on that door
// whose address a page answers, every Build goal names a task, and a goal's label is its task's name, or
// pkg/tasks/testdata/gaps.yaml names the hole with the workstream that fills it (internal/cli TestCapabilityBySurface
// holds the CLI, MCP and docs columns over the same file).
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { load } from 'js-yaml';
import TASKS from '../../lib/generated/tasks.json' with { type: 'json' };
import { DOOR_TITLE } from './doors.ts';
import { DOOR_LINE } from './doorLines.ts';
import { BUILD_DOORS, BUILD_GOALS } from './vocab.ts';
import { CF_GOALS } from '../data/api/arrives.ts';
import { route } from '../router.ts';

type Gap = { task?: string; goal?: string; surface: string; owner: string; why: string };
const gaps = (load(readFileSync(join(__dirname, '../../../../../tasks/testdata/gaps.yaml'), 'utf8')) as Gap[]).filter((g) => g.surface.startsWith('dashboard'));
const key = (surface: string, what: string) => `${surface}: ${what}`;

it('every Build door reads its title and line from the task registry', () => {
  expect(BUILD_DOORS.map((d) => d.t)).toEqual(BUILD_DOORS.map((d) => DOOR_TITLE[d.id]));
  expect(Object.keys(DOOR_LINE).sort()).toEqual(BUILD_DOORS.map((d) => d.id).sort());
});

// a door title in copy (a trail, back link, origin, palette entry, story line or sentence) written by hand keeps the old
// title when the glossary renames the door, so copy names a door only through kit/doors.ts DOOR_TITLE: a title is caught
// as a whole label in a list or call, after a trail separator (Build › The catalog) or mid-sentence (offered from The catalog)
it('names a Build door in copy only through DOOR_TITLE', () => {
  const src = join(__dirname, '../..');
  const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const titles = Object.values(DOOR_TITLE);
  const t = titles.map(esc).join('|');
  const named = new RegExp(`['"\`](${t})(['"\`]\\s*[,\\])]|\\s*[›>])|[a-z,›>:]\\s+(${t})\\b`);
  const copy = (l: string) => /^\s*(\/\/|\*|\/\*|<!--)/.test(l) ? '' : l.replace(/\s\/\/\s.*$/, '').replace(/<!--.*?-->/g, '');
  for (const title of titles) for (const l of [`['${title}', '#/build']`, `'Build › ${title} › Import'`, `offered from ${title}, each`, `A('Build: ${title}', h)`, `['Build', '${title} > Offer to teams']`]) expect(named.test(copy(l)), `the detector catches ${l}`).toBe(true);
  expect(named.test(copy('// offered from The catalog')) || named.test('The platform provisions it') || named.test("${s || 'A service'} declares")).toBe(false);
  const hits: string[] = [];
  for (const f of readdirSync(src, { recursive: true }) as string[]) {
    if (!/\.(ts|svelte)$/.test(f) || /\.test\.ts$|testkit|generated/.test(f)) continue;
    readFileSync(join(src, f), 'utf8').split('\n').forEach((l, i) => { if (named.test(copy(l))) hits.push(`${f}:${i + 1}: ${l.trim().slice(0, 120)}`); });
  }
  expect(hits).toEqual([]);
});

// #706 4.1: Home's first-run steps are the registry's rows marked home: first-run, each with a page a route answers
it("lists Home's first-run steps from the registry, each opening a page", () => {
  const steps = (TASKS as { name: string; home?: string; page?: string; cli?: string }[]).filter((t) => t.home === 'first-run');
  expect(steps.map((t) => t.name)).toEqual(['Create a service', 'Add Pacto to CI', 'Invite a teammate', 'Set a spending budget']);
  for (const t of steps) {
    expect(t.page || t.cli, `${t.name}: no page and no command`).toBeTruthy();
    if (t.page) expect(route(t.page).kind, `${t.name}: ${t.page} is no page`).not.toBe('missing');
  }
});

it('every task behind a door has a Build goal there, every goal names a task and its label is the task name, or a gap names the hole', () => {
  const holes = new Map<string, string>();
  for (const t of TASKS.filter((x) => 'door' in x || 'goal' in x)) {
    const g = BUILD_GOALS[t.goal ?? ''];
    expect(g, `${t.name}: goal ${t.goal}`).toBeDefined();
    expect(g![0], `${t.name}: its goal ${t.goal} sits behind the ${g![0]} door, the registry says ${t.door}`).toBe(t.door);
    expect(route(g![1]).kind, `${t.name}: ${g![1]} is no page`).not.toBe('missing');
    const label = CF_GOALS.find(([id]) => id === t.goal)?.[1];
    if (label !== t.name) holes.set(key('dashboard-label', t.name), `Build says ${label}`);
  }
  for (const goal of Object.keys(BUILD_GOALS)) {
    if (!TASKS.some((t) => t.goal === goal)) holes.set(key('dashboard', goal), 'no task of the registry starts here');
  }
  const listed = new Set(gaps.map((g) => key(g.surface, g.task ?? g.goal ?? '')));
  expect([...holes.keys()].filter((k) => !listed.has(k)).map((k) => `${k} (${holes.get(k)})`), 'holes gaps.yaml does not name').toEqual([]);
  expect([...listed].filter((k) => !holes.has(k)), 'stale gaps: the dashboard does them now').toEqual([]);
  for (const g of gaps) expect(g.owner, key(g.surface, g.task ?? g.goal ?? '')).toMatch(/^(W([1-9]|1[0-3])|rule)$/);
});
