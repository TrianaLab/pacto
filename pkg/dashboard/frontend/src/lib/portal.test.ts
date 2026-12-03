import { describe, it, expect } from 'vitest';
import { portalHref } from './portal.ts';

describe('portalHref', () => {
  const portal = { name: 'Catalog', entityURL: 'https://catalog.example/catalog/{namespace}/{kind}/{name}?owner={owner}&k={key}' };
  it('fills every placeholder URL-encoded', () => {
    expect(portalHref(portal, { kind: 'service', key: 'shop/pay', name: 'pay ments', namespace: 'shop', owner: 'team-a' }))
      .toBe('https://catalog.example/catalog/shop/service/pay%20ments?owner=team-a&k=shop%2Fpay');
  });
  it('gives no link when a used placeholder is empty or no portal is set', () => {
    expect(portalHref(portal, { kind: 'service', key: 'pay', name: 'pay', owner: 'team-a' })).toBe('');
    expect(portalHref(null, { kind: 'service' })).toBe('');
    expect(portalHref({ name: 'P', entityURL: 'https://p.example/{name}' }, { name: 'pay' })).toBe('https://p.example/pay');
  });
});
