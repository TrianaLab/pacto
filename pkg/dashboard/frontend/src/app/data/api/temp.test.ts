import { describe, it, expect } from 'vitest';
import { tempOf } from './delivery.ts';

describe('tempOf', () => {
  it('lists a temporary environment several services share once, with its earliest end', () => {
    const env = { temporary: [{ name: 'pr-482', service: 'b', expires: '2026-12-09T00:00:00Z' }, { name: 'pr-482', service: 'a', expires: '2026-12-08T00:00:00Z' }, { name: 'pr-9', service: 'a', expires: '2026-12-10T00:00:00Z' }] } as never;
    expect(tempOf(env).map((t) => [t.name, t.service, t.expires])).toEqual([['pr-482', 'a', '2026-12-08T00:00:00Z'], ['pr-9', 'a', '2026-12-10T00:00:00Z']]);
  });
});

describe('tempOf previews', () => {
  it('names a preview\'s owner and links it back to the canvas of the environment it previews from', () => {
    const env = { temporary: [{ name: 'preview-ab12', service: 'shop', expires: '2026-12-09T00:00:00Z', owner: 'alice', from: 'staging' }, { name: 'pr-9', service: 'a', owner: 'payments' }] } as never;
    const T = tempOf(env), pv = T.find((t) => t.name === 'preview-ab12')!, pr = T.find((t) => t.name === 'pr-9')!;
    expect([pv.owner, pv.canvas], 'on the service it runs (r5 B3)').toEqual(['alice', '#/services/shop?edit=1&env=staging&preview=preview-ab12']);
    expect([pr.owner, pr.canvas]).toEqual(['payments', '']);
  });
});
