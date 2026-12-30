// R12-18 (RC03), the property over every registered write operation and every draft kind: a successful send of an object,
// heard from the one write path (data/write.ts onWritten), leaves no local draft keyed to that object, nor an unnamed draft
// of the same editor kept from before its name was typed; an ask of a kept draft (the platform map) leaves it with nothing
// unsaved. A new operation (WRITE) or draft kind (DRAFT_KINDS) is driven here without a line added.
import { it, expect } from 'vitest';
import * as store from './draftStore.ts';
import { WRITE } from './write.ts';

const ops = Object.keys(WRITE) as (keyof typeof WRITE)[];
const values: Record<string, (n: string) => unknown> = {
  'platform-map': () => ({ gates: ['a'] }), 'platform-map-code': () => 'gates: [a]', wizard: (n) => ({ goal: 'offer', name: n }),
  canvas: (n) => ({ scope: n, nodes: [{ kind: 'service', name: n }], edges: [] }),
};
it('every draft kind has a value here', () => expect(Object.keys(store.DRAFT_KINDS).sort()).toEqual(Object.keys(values).sort()));
for (const op of ops) for (const kind of Object.keys(store.DRAFT_KINDS)) {
  it(`${op} over a ${kind} draft`, () => {
    for (const k of Object.keys(localStorage)) if (k.startsWith('pacto.draft:') || k.startsWith('pacto.sent')) localStorage.removeItem(k);
    const recName = kind === 'wizard' ? 'offer' : kind === 'canvas' ? 'pg' : 'platform-map';
    const named = store.save(kind, recName, values[kind]('pg'), { base: { rev: 'r1', value: null }, source: 'a' });
    const target = named.target;
    // an unnamed draft of the same editor, from another source, kept before its name was typed
    if (kind === 'wizard') store.save(kind, recName, values[kind](''), { base: { rev: 'r1', value: null }, source: 'b' });
    store.heard(op, target, 'p1');
    const left = store.all().filter((r) => r.kind === kind);
    const fx = store.DRAFT_EFFECT[op];
    if (fx === 'clear' || (fx === 'asked' && store.ASK_EFFECT[kind] === 'sent')) expect(left, 'no draft of the sent object is left').toEqual([]);
    else if (fx === 'asked') expect(left.every((r) => JSON.stringify(r.asked) === JSON.stringify(r.value)), 'an ask leaves nothing unsaved').toBe(true);
    else expect(left.some((r) => store.mine(r, target)), 'an operation that writes no draft object keeps it').toBe(true);
  });
}

// R18-05 (RC46): withdrawing the proposal a kept draft (the platform map) was asked as takes the draft with it, so the map
// draws the published view again; withdrawing another proposal leaves it
it('withdrawing the proposal a kept draft was asked as drops that draft', () => {
  for (const k of Object.keys(localStorage)) if (k.startsWith('pacto.draft:') || k.startsWith('pacto.sent')) localStorage.removeItem(k);
  const r = store.save('platform-map', 'platform-map', { gates: ['a'] }, { base: { rev: 'r1', value: null }, source: 'a' });
  store.heard('blockDraftAsk', r.target, 'p1');
  expect(store.all().filter((x) => x.kind === 'platform-map').map((x) => x.proposal)).toEqual(['p1']);
  store.heard('blockDraftWithdraw', { kind: 'draft', name: 'other' });
  expect(store.all().filter((x) => x.kind === 'platform-map'), 'another withdrawal leaves it').toHaveLength(1);
  store.heard('blockDraftWithdraw', { kind: 'draft', name: 'p1' });
  expect(store.all().filter((x) => x.kind === 'platform-map'), 'its own withdrawal drops it').toEqual([]);
});

// the write names the object the withdrawn draft edits (write.ts prep: ladder/platform-map) and answers the draft's id
it('a withdrawal answered with the draft id drops the kept draft of the object it names', () => {
  for (const k of Object.keys(localStorage)) if (k.startsWith('pacto.draft:') || k.startsWith('pacto.sent')) localStorage.removeItem(k);
  const r = store.save('platform-map', 'platform-map', { gates: ['a'] }, { base: { rev: 'r1', value: null }, source: 'a' });
  store.heard('blockDraftAsk', r.target, 'p1');
  store.heard('blockDraftWithdraw', r.target, 'p2');
  expect(store.all().filter((x) => x.kind === 'platform-map'), 'another id leaves it').toHaveLength(1);
  store.heard('blockDraftWithdraw', r.target, 'p1');
  expect(store.all().filter((x) => x.kind === 'platform-map'), 'its own id drops it').toEqual([]);
});
