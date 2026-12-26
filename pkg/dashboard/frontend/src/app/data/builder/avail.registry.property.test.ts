// R13-11 (RC86): one registry answer per block. For every block of a fleet (in the registry's index, published only by its
// own CI so the fleet alone reads it, found running with no contract, or named nowhere), the declare door (canvas blockedOf),
// the Add list's shared gateways (catalog sharedWhy) and the call planning (refOf) classify it the same way through heldOf:
// published blocks are never "no published contract" nor "the registry holds no published revision", and a block nobody
// published is both. A pending offering shows in the Add list with its waiting hint, never hidden behind Show not offered.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { heldOf, declaredOf } from './avail.ts';
import { sharedWhy } from './catalog.ts';
import { blockedOf, paletteOf, type Canvas } from '../../views/arrives/canvas.ts';

const FLEET = { names: ['orders', 'payments-service', 'edge-gateway', 'legacy-billing'], inferred: ['legacy-billing'] };
const INDEX = { orders: 'oci://reg/orders:1.0.0' };
const BLOCKS: [string, boolean][] = [['orders', true], ['payments-service', true], ['edge-gateway', true], ['legacy-billing', false], ['ghost', false]];

describe('R13-11: declare, the Add list and the call planning read one registry answer (RC86)', () => {
  const held = heldOf({ refs: INDEX, declared: declaredOf(FLEET) });
  for (const [name, published] of BLOCKS) it(`${name} is ${published ? 'published' : 'not published'} on every door`, () => {
    expect(!!held[name]).toBe(published);
    // the declare door: a new service calling it
    const c: Canvas = { env: 'test', scope: 'x', nodes: [{ id: 's', kind: 'service', name: 'x', start: { k: 'scratch' } }, { id: 't', kind: 'service', name, pub: true }], edges: [{ id: 'e', kind: 'dep', from: 's', to: 't' }] };
    const refused = blockedOf(c, [], undefined, [], held);
    expect(/no published contract/.test(refused?.message ?? ''), 'declare').toBe(!published);
    // the Add list's shared gateway entry
    const why = sharedWhy({ name: 'x', envs: ['test'] }, !!held[name], { envs: ['test'], domains: { test: 'apps.example.io' }, certs: ['*.test.apps.example.io'] });
    expect(why.includes('registry holds no published revision'), 'the Add list').toBe(!published);
  });
  it('the builder reads heldOf for both doors, never the bare block list', () => {
    const src = readFileSync(join(__dirname, '../../views/arrives/ServiceBuilder.svelte'), 'utf8');
    expect(src).toMatch(/blockedOf\(c, offs, pairs \?\? undefined, reading, refsWhole \? held : undefined\)/);
    expect(src).toMatch(/sharedOffered\(gwCands, held,/);
    expect(src, 'a pending offering is listed with its hint').toMatch(/!p\.muted \|\| p\.key\.startsWith\('wait:'\)/);
  });
  it('a pending offering is in the Add list with its waiting hint', () => {
    const pal = paletteOf([], [], new Map([['s3-bucket', 'waits for team platform to review it']]));
    expect(pal.find((x) => x.key === 'wait:s3-bucket')).toMatchObject({ group: 'Waiting for review', muted: 'proposed: it waits for team platform to review it' });
  });
});
