import { describe, it, expect } from 'vitest';
import { rankHits } from './rank.ts';

// the demo's answer for "orders", in the server's kind-then-key order
const hits = [
  { kind: 'domain', name: 'orders' },
  { kind: 'external', name: 'orders-db' },
  { kind: 'owner', name: 'orders' },
  { kind: 'service', name: 'orders-service' },
  { kind: 'service', name: 'orders' },
  { kind: 'service', name: 'back-orders' },
];

describe('find box ranking', () => {
  it('puts an exact service name above a domain, a team and every prefix match', () => {
    expect(rankHits(hits, 'orders').map((h) => `${h.kind}:${h.name}`)).toEqual(['service:orders', 'domain:orders', 'owner:orders', 'external:orders-db', 'service:orders-service', 'service:back-orders']);
  });
  it('focuses a full service name typed in any case and with spaces around it', () => {
    expect(rankHits(hits, '  Orders-Service ')[0]).toEqual({ kind: 'service', name: 'orders-service' });
  });
  it('keeps the server order when nothing is named what you typed', () => {
    expect(rankHits(hits, 'rde').map((h) => h.name)).toEqual(hits.map((h) => h.name));
  });
});
