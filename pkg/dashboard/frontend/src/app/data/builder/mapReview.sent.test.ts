// R16-07 (RC46): a platform map change that was sent leaves this browser's unsent drafts. A host's own availability edits
// (the service builder's canvas, a create flow) are planned over the published map alone: the stored platform map draft's
// ask and Code text are never theirs, so the builder never offers the sent change back as its inverse; and no list of drafts
// "not sent yet" names a draft whose every edit an ask holds.
import { it, expect, afterEach } from 'vitest';
import { mapOf, edLoad, edSave, edAsked, edRenameLadder, edSaveCode, type PlatformMap } from '../api/arrives.ts';
import { mapPlan, availPlan } from './mapReview.ts';
import { localAt, pendingAt } from './drafts.ts';
import * as store from '../draftStore.ts';

afterEach(() => localStorage.clear());
const meta = { asOf: '2026-12-05T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages',
    segments: [{ from: 'dev', to: 'prod', stages: 1, gates: [{ type: 'check', rule: 'The contract check passes', state: 'clear', stages: 1, group: 'services' }] }] }] };

it('a sent platform map draft is never planned again by a host\'s own draft, nor listed as not sent (R16-07)', () => {
  const map = mapOf(ENV as never) as NonNullable<PlatformMap>;
  const d = edLoad(map);
  edRenameLadder(d, 'web', 'website'); edSave(d);
  expect(mapPlan(map, d).length, 'the edit is unsent').toBeGreaterThan(0);
  expect(localAt({ build: true }, '').some((l) => l.kind === 'platform-map'), 'listed on Build while unsent').toBe(true);
  // the send: the ask holds every edit (the map stays the open draft the next ask adds to)
  edAsked(d);
  expect(mapPlan(map, d), 'nothing of the stored draft is unsent').toEqual([]);
  expect(localAt({ build: true }, '').some((l) => l.kind === 'platform-map'), 'a sent draft is no unsent draft').toBe(false);
  expect(store.all().filter(store.unsent).map((r) => r.kind)).not.toContain('platform-map');
  // a service builder reopened over the published map: its own edits are none, so its plan is empty, never the inverse
  expect(availPlan(map, undefined), 'the builder plans nothing of the sent map').toEqual([]);
  // the stored draft's typed Code text is that draft's, never the builder's
  edSaveCode('kind: platform-map\n');
  expect(availPlan(map, undefined)).toEqual([]);
});

it('Elsewhere names only the person\'s own drafts of other objects, never another author\'s (R16-07)', () => {
  const l = { drafts: [{ id: 'a', kind: 'offering', name: 's3-bucket', author: 'pay-agent' }, { id: 'b', kind: 'offering', name: 'queue-2', author: 'alice' }] } as never;
  const at = pendingAt(l, { kind: 'service', name: 'payments-worker' }, [], 'alice')!;
  expect(at.elsewhere.map((x) => x.key)).toEqual(['b']);
});
