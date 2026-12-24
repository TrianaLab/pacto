// R10-22 (RC67): a golden path's start reads what it builds from: its template's reference, its contract and the slots it
// leaves open, which the builder asks for when a service starts from it (never a start that skips them)
import { it, expect, vi } from 'vitest';
vi.mock('./offerings.ts', () => ({ goldenPath: async () => ({ contract: 'service:\n  name: http-service\n', d: { service: { template: { instantiate: { ref: 'oci://reg/gp/http-service:1.0.0@sha256:' + 'a'.repeat(64) }, unresolvedRequirements: { items: [{ ref: 'database', from: {} }, { ref: '', from: {} }] } } } } }) }));
import { gpExpansion } from './build.ts';
it('answers the slots the golden path leaves open', async () => {
  const x = await gpExpansion('http-service');
  expect('why' in x).toBe(false);
  if (!('why' in x)) { expect(x.open).toEqual(['database']); expect(x.doc).toMatchObject({ service: { name: 'http-service' } }); }
});
