// R13-22 (RC63): every page header offers its destructive actions (a removal, or the ask for one) under More only, through
// PageHeader's dels; no header snippet draws a DelMenu or a component that does (eu-prod led with "Ask to remove from the
// fleet"). And a service's header keeps its Change door and More on every tab, its Changes tab included.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname);
const files = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? (e.name === 'testdata' ? [] : files(join(d, e.name))) : e.name.endsWith('.svelte') ? [join(d, e.name)] : []));
const all = files(SRC).map((f) => ({ rel: relative(SRC, f), src: readFileSync(f, 'utf8') }));

it('draws no removal inside a page header except under its More (dels)', () => {
  const bad: string[] = [];
  for (const f of all) for (const m of f.src.matchAll(/<PageHeader\b[\s\S]*?<\/PageHeader>/g)) {
    if (/<DelMenu\b/.test(m[0])) bad.push(`${f.rel}: a DelMenu in the header`);
    for (const a of m[0].matchAll(/<MemberActs\b[^>]*>/g)) if (!/remove=\{false\}/.test(a[0])) bad.push(`${f.rel}: MemberActs draws its removal in the header`);
  }
  expect(bad).toEqual([]);
}, 60_000);

it('keeps the service header\'s Change door and More on its Changes tab', () => {
  const vc = all.find((f) => f.rel === 'views/changes/ViewChanges.svelte')!.src;
  const head = vc.match(/\{#if tabbed\}[\s\S]*?<\/PageHeader>/)![0];
  expect(head).toMatch(/editDoor|editD/);
  expect(head).toMatch(/data-svc-change/);
  expect(head).toMatch(/\{#snippet more\(\)\}/);
  expect(head).toMatch(/owner=\{/);
});
