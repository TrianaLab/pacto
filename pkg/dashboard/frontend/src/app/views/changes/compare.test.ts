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
  expect(all.filter((f) => f.rel.endsWith('.svelte') && /<AggDiff\b|\bcmp\.changes\b|RevisionCompare\['changes'\]/.test(f.src)).map((f) => f.rel).sort()).toEqual(['app/views/changes/AggDiff.svelte', 'app/views/changes/ViewChanges.svelte', 'app/views/entity/ViewContract.svelte']);
  // R6-26 (RC56): a service's Changes tab leads with the same component for its pair, above who it would break
  const vcs = all.find((f) => f.rel === 'app/views/changes/ViewChanges.svelte')!.src;
  expect(vcs.indexOf('<AggDiff')).toBeLessThan(vcs.indexOf('<Fig question='));
  // the impact answer's change list is drawn only for a proposal, which has no revision to compare; a published pair links
  const vc = all.find((f) => f.rel === 'app/views/changes/ViewChanges.svelte')!.src;
  expect(vc).toMatch(/\{#if !proposal && !ev && fr && to\}<p class="more" data-compare-link><a href=\{compareHref\(/);
  expect(all.filter((f) => f.rel.endsWith('.svelte') && /changeText\(/.test(f.src)).map((f) => f.rel)).toEqual(['app/views/changes/ViewChanges.svelte']);
  // the line diff is the review of a draft against its published file, never a compare of two revisions
  expect(all.filter((f) => /\blineDiff\(/.test(f.src)).map((f) => f.rel).sort()).toEqual(['app/kit/ChangeFlow.svelte', 'app/kit/lineDiff.ts']);
});

it('links every compare through compareHref, never an address written by hand', () => {
  const bad = all.filter((f) => f.rel !== 'app/kit/doors.ts').flatMap((f) => f.src.split('\n').map((l, i) => [l, i] as const).filter(([l]) => /[?&]compare=\$?\{?|\?compare=' \+/.test(l) && !/^\s*\/\//.test(l)).map(([l, i]) => `${f.rel}:${i + 1}: ${l.trim().slice(0, 100)}`));
  expect(bad).toEqual([]);
  const h = compareHref('payments', '1.2.0', '2.0.0');
  expect(h).toBe('#/services/payments/contract?compare=1.2.0..2.0.0');
  expect(route(h).kind).toBe('area');
  expect(COMPARE_VIEW).toBe('Compare two revisions');
});
