// R13-11 (RC86): one registry answer per block. For every block of a fleet (in the registry's index, published only by its
// own CI so the fleet alone reads it, found running with no contract, or named nowhere), a call the builder plans (canvas changesOf),
// and the Add list's shared gateways (catalog sharedWhy) classify it the same way through the one served answer (pkg/facts
// registry.held, read once per name by the builder): a published block is called by its reference and never "the registry holds no published revision", and a block nobody
// published is called by name (the kernel resolves or refuses it) and is both. A pending offering shows in the Add list with its waiting hint, never hidden behind Show not offered.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { sharedWhy } from './catalog.ts';
import { changesOf, paletteOf, type Canvas } from '../../views/arrives/canvas.ts';

// registry.held per name: the reference the registry index holds; a name it lists nothing for is absent
const HELD: Record<string, string> = { orders: 'oci://reg/orders:1.0.0', 'payments-service': 'oci://reg/payments-service:2.0.0', 'edge-gateway': 'oci://reg/edge-gateway:1.1.0' };
const BLOCKS: [string, boolean][] = [['orders', true], ['payments-service', true], ['edge-gateway', true], ['legacy-billing', false], ['ghost', false]];

describe('R13-11: declare, the Add list and the call planning read one registry answer (RC86)', () => {
  const held = HELD;
  for (const [name, published] of BLOCKS) it(`${name} is ${published ? 'published' : 'not published'} on every door`, () => {
    expect(!!held[name]).toBe(published);
    // a call the builder plans: by the reference the registry holds, else by name
    const c: Canvas = { env: 'test', scope: 'x', nodes: [{ id: 's', kind: 'service', name: 'x', start: { k: 'existing' }, pub: true }, { id: 't', kind: 'service', name, pub: true }], edges: [{ id: 'e', kind: 'dep', from: 's', to: 't' }] };
    const dep = (changesOf(c, [], held).now[0].edit as { add_dependencies: { ref?: string }[] }).add_dependencies[0];
    expect(!!dep.ref, 'the call').toBe(published);
    // the Add list's shared gateway entry
    const why = sharedWhy({ name: 'x', envs: ['test'] }, !!held[name], { envs: ['test'], domains: { test: 'apps.example.io' }, certs: ['*.test.apps.example.io'] });
    expect(why.includes('registry holds no published revision'), 'the Add list').toBe(!published);
  });
  it('the builder reads registry.held for both doors, never the bare block list', () => {
    const src = readFileSync(join(__dirname, '../../views/arrives/ServiceBuilder.svelte'), 'utf8');
    expect(src).toMatch(/fact\('registry\.held', \{ object: n \}\)/);
    expect(src).not.toMatch(/listBlocks\(\{ kind: 'service'/);
    expect(src, 'a call waits for the registry answer of the service it calls').toMatch(/const refUnread = \$derived\(refsWhole \? \[\] :/);
    expect(src).toMatch(/sharedOffered\(gwCands, refs,/);
    expect(src, 'a pending offering is listed with its hint').toMatch(/!p\.muted \|\| p\.key\.startsWith\('wait:'\)/);
  });
  it('a pending offering is in the Add list with its waiting hint', () => {
    const pal = paletteOf([], [], new Map([['s3-bucket', 'waits for team platform to review it']]));
    expect(pal.find((x) => x.key === 'wait:s3-bucket')).toMatchObject({ group: 'Waiting for review', muted: 'proposed: it waits for team platform to review it' });
  });
});
