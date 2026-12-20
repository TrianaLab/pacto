// cold test 13 C15 and M3: one publish label and one route ownership sentence, read by every review
import { it, expect } from 'vitest';
import { publishLabel, routeSign } from './changeFlow.ts';

it('builds every publish label with one rule: the version it makes, else what it adds, else how many changes', () => {
  expect(publishLabel('Publish', { n: 2, name: 'payments-webhooks', ver: '1.9.0', what: 'cache for payments-webhooks' })).toBe('Publish payments-webhooks 1.9.0');
  expect(publishLabel('Request', { n: 1, what: 'database' })).toBe('Request database');
  expect(publishLabel('Publish', { n: 1 })).toBe('Publish 1 change');
  expect(publishLabel('Publish', { n: 2 })).toBe('Publish 2 changes');
  expect(publishLabel('Publish', { n: 1, name: 'x' }), 'no version planned yet: the count').toBe('Publish 1 change');
});

it('says a route belongs to the service the gateway sends traffic to, and what the gateway team keeps', () => {
  expect(routeSign({ name: 'edge-gateway', owner: 'bookings' })).toBe('edge-gateway belongs to team bookings, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team bookings keeps the shared gateway running for every service that routes through it');
});
