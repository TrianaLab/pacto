// RC56 (audit r3 W37, B7): one compare view. What changed between two revisions of a contract is rendered by one
// component (AggDiff, on the contract page's Compare two revisions) and every other place links there through
// compareHref. The class detector: a second renderer of a revision diff, or a compare address written by hand, fails here.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { compareHref, COMPARE_VIEW } from '../../kit/doors.ts';
import { route } from '../../router.ts';

const SRC = join(__dirname, '../../..');
const files = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? (e.name === 'generated' ? [] : files(join(d, e.name))) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(d, e.name)] : []));
const all = files(SRC).map((f) => ({ rel: relative(SRC, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));

it('renders a revision diff in one component', () => {
  // the compare answer is drawn only by AggDiff (ViewContract hands it over); a component drawing it is a second renderer
  // R13-28 (RC94): one version-diff view per object, the service's Changes tab; the contract page draws none
  expect(all.filter((f) => f.rel.endsWith('.svelte') && /<AggDiff\b|\bcmp\.changes\b|RevisionCompare\['changes'\]/.test(f.src)).map((f) => f.rel).sort()).toEqual(['app/views/changes/AggDiff.svelte', 'app/views/changes/ViewChanges.svelte']);
  // #706 4.1: a service's Changes tab leads with who it would break; the same component for its pair opens below, behind
  // What changed
  const vcs = all.find((f) => f.rel === 'app/views/changes/ViewChanges.svelte')!.src;
  expect(vcs.indexOf('<AggDiff')).toBeGreaterThan(vcs.indexOf('<Fig question='));
  expect(vcs).toMatch(/<details class="sec md" id="chg-diff" data-chg-diff><summary class="h4">What changed<\/summary><AggDiff /);
  // the impact answer's change list is drawn only for a proposal, which has no revision to compare; a published pair links
  const vc = all.find((f) => f.rel === 'app/views/changes/ViewChanges.svelte')!.src;
  expect(vc).toMatch(/\{#if !proposal && !ev && cmp\}<p class="more" data-compare-link><a href="#chg-diff">/);
  // no door on the Changes tab leaves the object it compares (Check another went to Home)
  expect(vc).not.toMatch(/href="#\/"/);
  expect(all.filter((f) => f.rel.endsWith('.svelte') && /changeText\(/.test(f.src)).map((f) => f.rel)).toEqual(['app/views/changes/ViewChanges.svelte']);
  // the line diff is the review of a draft against its published file, never a compare of two revisions
  expect(all.filter((f) => /\blineDiff\(/.test(f.src)).map((f) => f.rel).sort()).toEqual(['app/kit/ChangeFlow.svelte', 'app/kit/lineDiff.ts']);
});

it('links every compare through compareHref, never an address written by hand', () => {
  const bad = all.filter((f) => f.rel !== 'app/kit/doors.ts').flatMap((f) => f.src.split('\n').map((l, i) => [l, i] as const).filter(([l]) => /[?&]compare=\$?\{?|\?compare=' \+/.test(l) && !/^\s*\/\//.test(l)).map(([l, i]) => `${f.rel}:${i + 1}: ${l.trim().slice(0, 100)}`));
  expect(bad).toEqual([]);
  const h = compareHref('payments', '1.2.0', '2.0.0');
  expect(h).toBe('#/services/payments/changes?compare=1.2.0..2.0.0');
  expect(route(h).kind).toBe('area');
  // every diff door resolves to the same route: the Changes tab of the same object (the contract page's old address
  // redirects there, the history's form and chips write compareHref)
  expect((route(h) as { key: string }).key).toBe((route('#/services/payments/changes') as { key: string }).key);
  const doors = ['app/views/changes/HistorySection.svelte', 'app/views/entity/ViewContract.svelte'];
  for (const d of doors) expect(all.find((f) => f.rel === d)!.src, d).toMatch(/compareHref\(/);
  expect(COMPARE_VIEW).toBe('Compare two revisions');
});

// R13-28 (RC94): a change's revision tag is worded by its kind: a removed operation was removed in a revision, never introduced
import { stepTag } from './changes.ts';
import { valuesOf } from '../../data/states.ts';
import openapi from '../../../lib/generated/openapi.json' with { type: 'json' };
it('words the revision tag by the change kind, for every kind the compare answers', () => {
  const kinds = (openapi as unknown as { components: { schemas: Record<string, { properties: Record<string, { enum?: string[] }> }> } }).components.schemas['Fleet.CompareChange'].properties.type.enum!;
  expect(kinds.length).toBeGreaterThan(2);
  for (const k of kinds) expect(valuesOf('change.step'), k).toContain(k);
  expect(stepTag('removed', '2.0.0')).toBe('removed in 2.0.0');
  expect(stepTag('added', '2.0.0')).toBe('added in 2.0.0');
  expect(stepTag('modified', '2.0.0')).toBe('changed in 2.0.0');
  expect(all.find((f) => f.rel === 'app/views/changes/AggDiff.svelte')!.src).not.toMatch(/introduced in \{/);
});
