// R12-16 (RC67): the editor reads (schema slots, current draft). For every kind of slot a golden path leaves open (an
// offering, a named block, a policy reference with or without a tag), filling it in the draft closes it, and a block the
// draft holds that the service does not use leaves it open: "Choose database" never loops once the draft holds one.
import { describe, it, expect } from 'vitest';
import { openSlots } from './states.ts';

const SVC = 'svc';
const KINDS = [
  { slot: 'database', fill: { name: 'database', offering: 'postgresql' } },
  { slot: 'postgresql', fill: { name: 'db', offering: 'postgresql' } },
  { slot: 'http-standards', fill: { name: 'http-standards', policy: 'oci://reg/policies/http-standards:1.0.0' } },
  { slot: 'oci://reg/policies/http-standards:1.0.0', fill: { name: 'p', policy: 'oci://reg/policies/http-standards' } },
  { slot: 'oci://reg/offerings/cache', fill: { name: 'cache', offering: 'cache' } },
];

describe('R12-16: a slot the draft fills is no longer open (RC67)', () => {
  it.each(KINDS)('$slot', ({ slot, fill }) => {
    const open = [slot, 'queue'];
    const empty = { nodes: [{ id: SVC, name: SVC }], edges: [] };
    expect(openSlots(open, empty, SVC)).toEqual(open);
    const loose = { nodes: [...empty.nodes, { id: 'b', ...fill }], edges: [] };
    expect(openSlots(open, loose, SVC), 'a block the service does not use fills nothing').toEqual(open);
    const used = { nodes: loose.nodes, edges: [{ from: SVC, to: 'b' }] };
    expect(openSlots(open, used, SVC)).toEqual(['queue']);
  });
  it('every slot filled leaves none open', () => {
    const nodes = [{ id: SVC, name: SVC }, ...KINDS.map((k, i) => ({ id: `n${i}`, ...k.fill }))];
    const edges = KINDS.map((_, i) => ({ from: SVC, to: `n${i}` }));
    expect(openSlots(KINDS.map((k) => k.slot), { nodes, edges }, SVC)).toEqual([]);
  });
});
