import { describe, it, expect } from 'vitest';
import { tempOf } from './delivery.ts';

describe('tempOf', () => {
  it('lists a temporary environment several services share once, with its earliest end', () => {
    const env = { temporary: [{ name: 'pr-482', service: 'b', expires: '2026-12-09T00:00:00Z' }, { name: 'pr-482', service: 'a', expires: '2026-12-08T00:00:00Z' }, { name: 'pr-9', service: 'a', expires: '2026-12-10T00:00:00Z' }] } as never;
    expect(tempOf(env).map((t) => [t.name, t.service, t.expires])).toEqual([['pr-482', 'a', '2026-12-08T00:00:00Z'], ['pr-9', 'a', '2026-12-10T00:00:00Z']]);
  });
});
