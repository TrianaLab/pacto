import { describe, it, expect } from 'vitest';

import { obsUrlOf } from './entity.ts';
describe('obsUrlOf (D-76)', () => {
  const rev = (items: { category?: string; evidence?: string }[]) => ({ readiness: { checks: { items } } }) as never;
  it('links the contract observability claim, never another category or a non-URL', () => {
    expect(obsUrlOf(rev([{ category: 'incident-response', evidence: 'https://runbooks.example/a' }, { category: 'observability', evidence: 'https://grafana.example/d/a' }]))).toBe('https://grafana.example/d/a');
    expect(obsUrlOf(rev([{ category: 'observability', evidence: 'see the wiki' }]))).toBe('');
    expect(obsUrlOf({} as never)).toBe('');
  });
  it('else reads a metadata entry named observability, never another key', () => {
    const meta = (items: { key: string; value: string }[]) => ({ metadata: { items } }) as never;
    expect(obsUrlOf(meta([{ key: 'acme.io/tier', value: 'https://x.example' }, { key: 'acme.io/observability', value: 'https://grafana.example/d/b' }]))).toBe('https://grafana.example/d/b');
    expect(obsUrlOf(meta([{ key: 'acme.io/observability-team', value: 'https://x.example' }]))).toBe('');
  });
});
