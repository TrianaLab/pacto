// M5 (unified audit round 3, RC50): every write a person makes is reviewed in one of the three reviews: ChangeFlow (the
// drawer: values, version, next steps, side effects, one verb, one sign, a done state naming the object), FixFlow, or
// ActionConfirm (a planned action's dialog, through kit/acting.ts actions.confirm). The rule: data/write.ts is called only
// from the modules those reviews run (REVIEWED, each with the review that reaches it). A view that still builds its own
// review is listed in OWN_REVIEW, which only shrinks: moving it to ChangeFlow takes it off, and a new one fails.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const REVIEWED: Record<string, string> = {
  'app/data/blockFlow.svelte.ts': 'ChangeFlow: flow.publish, the one Publish of the drawer',
  'app/data/blockSet.ts': 'ChangeFlow: flow.publish of an ordered set',
  'app/kit/propose.ts': 'ChangeFlow: flow.publish when the change goes to the owning team as a draft',
  'app/data/api/drafts.ts': 'ActionConfirm: draft-publish and draft-withdraw',
  'app/data/api/delivery.ts': 'ActionConfirm: approve, reject, withdraw, undo, raise and the ladder confirm',
  'app/data/api/home.ts': 'ActionConfirm: accept range',
  'app/data/api/arrives.ts': 'ActionConfirm: settings return to a version',
  'app/data/previews.ts': 'the Undo window of Discard (kit/acting.ts windowed), from ChangeFlow\'s temporary environment',
  'app/views/arrives/MapReview.svelte': 'ChangeFlow: the placements the reviewed map removes, right after its publish',
  'story/frames.ts': 'the story replays a reader\'s reviewed publish',
};
// views that still build their own review; each moves to ChangeFlow (owner noted), and this list only shrinks
const OWN_REVIEW: Record<string, string> = {
  'app/kit/Declare.svelte': 'lane build: the golden-path declare modal swaps to ChangeFlow',
  'app/views/arrives/ServiceBuilder.svelte': 'lane build: the temporary-environment review swaps to ChangeFlow',
  'app/views/arrives/Bundled.svelte': 'act',
  'app/views/arrives/ImplEdit.svelte': 'act',
  'app/views/arrives/ImportCanonical.svelte': 'act',
  'app/views/arrives/ViewSettings.svelte': 'act',
  'app/views/entity/OpsGroup.svelte': 'facts: the day-2 operation dialog',
  'app/views/ops/MemberActs.svelte': 'act',
  'app/views/ops/Producers.svelte': 'act',
  'app/views/ops/ViewConnect.svelte': 'act',
};
const files = (d: string): string[] => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? (n === 'generated' ? [] : files(p)) : /\.(ts|svelte)$/.test(n) && !/\.(test|spec|typetest)\.ts$/.test(n) ? [p] : []; });

it('only the reviews call the one write path', () => {
  const callers = files(SRC).map((f) => relative(SRC, f)).filter((rel) => rel !== join('app', 'data', 'write.ts') && /\b(write|send)\('[a-zA-Z]+'/.test(readFileSync(join(SRC, rel), 'utf8')));
  expect(callers.filter((c) => !REVIEWED[c] && !OWN_REVIEW[c]), 'write through ChangeFlow, FixFlow or ActionConfirm').toEqual([]);
  expect(Object.keys(OWN_REVIEW).filter((c) => !callers.includes(c)), 'no longer writes on its own: take it off OWN_REVIEW').toEqual([]);
});
