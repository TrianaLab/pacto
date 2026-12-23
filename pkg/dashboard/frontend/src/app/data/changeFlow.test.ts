// cold test 13 C15 and M3: one publish label and one route ownership sentence, read by every review
import { it, expect } from 'vitest';
import { publishLabel, routeSign } from './changeFlow.ts';

it('builds every publish label with one rule: the version it makes, else what it adds, else how many changes', () => {
  expect(publishLabel('Publish', { n: 2, name: 'payments-webhooks', ver: '1.9.0', what: 'cache for payments-webhooks' })).toBe('Publish payments-webhooks 1.9.0');
  expect(publishLabel('Request', { n: 1, what: 'database' })).toBe('Request database');
  // r13: a wizard that makes one object (Connect's source) names it, never counting its sentences as changes
  expect(publishLabel('Publish', { n: 5, name: 'argocd', one: true })).toBe('Publish argocd');
  expect(publishLabel('Publish', { n: 5, name: 'payments' })).toBe('Publish 5 changes');
  expect(publishLabel('Publish', { n: 1 })).toBe('Publish 1 change');
  expect(publishLabel('Publish', { n: 2 })).toBe('Publish 2 changes');
  expect(publishLabel('Publish', { n: 1, name: 'x' }), 'no version planned yet: the count').toBe('Publish 1 change');
});

it('says a route belongs to the service the gateway sends traffic to, and what the gateway team keeps', () => {
  expect(routeSign({ name: 'edge-gateway', owner: 'bookings' })).toBe('edge-gateway belongs to team bookings, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team bookings keeps the shared gateway running for every service that routes through it');
});

// V03 (RC02): Who publishes reads the one permission result: never 'You' for a view-only person
import { whoPublishes as wp, VIEW_ONLY_WHY as VOW } from './changeFlow.ts';
import { it as itV, expect as exV } from 'vitest';
itV('V03: a view-only person is never told they publish', () => {
  exV(wp({ view: true })).not.toMatch(/^You\b/);
  exV(wp({ view: true })).toContain('view-only');
  exV(VOW).toContain('Ask them');
  exV(wp({})).toMatch(/^You\./);
});
