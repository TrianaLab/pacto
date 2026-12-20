// Below the service scene (#452 composable blocks): Sends here from the fleet's sendsHere, bounded with "+N more", and
// Asks for access with Allow, which publishes the draft through the pending drafts' own publish.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import SendsHere from './SendsHere.svelte';
import { forget } from '../../data/core.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const show = (props: Record<string, unknown>) => { const t = document.body.appendChild(document.createElement('div')); apps.push(mount(SendsHere, { target: t, props: props as never })); flushSync(); return t; };

it('says who sends here, where each runs and its tenant, eight at a time with "+N more"', async () => {
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [] } as never);
  vi.spyOn(api, 'fleetEntities').mockImplementation(async (q) => ({ entities: q?.name === 'cart' ? [{ key: 'cart', label: 'cart', businessDomain: 'payments' }] : [] }) as never);
  const long = 'a-service-name-that-goes-on-and-on-past-any-column-width';
  const sends = [{ service: 'cart', via: 'observability.backend', cluster: 'B', tenant: 'payments.cart', admitted: true },
    ...Array.from({ length: 2000 }, (_, i) => ({ service: `team-${i}/${long}-${i}`, via: 'observability.backend', admitted: true }))];
  const el = show({ svc: 'obs-platform', sends });
  await settle();
  expect(el.querySelector('#s-sends-h')!.textContent).toBe('Sends here 2,001');
  expect(el.querySelector('[data-sends="payments/cart"]')!.textContent).toBe('payments/cart (cluster B, tenant payments.cart)');
  expect(el.querySelector<HTMLAnchorElement>('[data-sends="payments/cart"] a')!.getAttribute('href')).toBe('#/services/cart');
  expect(el.querySelectorAll('[data-sends]')).toHaveLength(8);
  const more = el.querySelector<HTMLButtonElement>('[data-sends-more]')!;
  expect(more.textContent).toBe('+1,993 more');
  more.click(); flushSync();
  // the rest pages, fifty at a time
  expect(el.querySelectorAll('[data-sends]')).toHaveLength(50);
  expect(el.querySelector('.pager, [data-pager], nav')).not.toBeNull();
});

it('lists each ask for access with Allow, the drafts\' own publish, and draws nothing when nobody sends or asks', async () => {
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd1', kind: 'service', name: 'obs-platform', author: 'ana', actorClass: 'person', authorSource: 'token', createdAt: '', expiresAt: '' }] } as never);
  vi.spyOn(api, 'blockDraftPlan').mockResolvedValue({ kind: 'service', name: 'obs-platform', base: 'configurations:\n  - name: lgtm\n    values:\n      ingest:\n        allow: []\n', declarations: 'configurations:\n  - name: lgtm\n    values:\n      ingest:\n        allow:\n          - payments/refunds\n' } as never);
  const el = show({ svc: 'obs-platform', sends: [{ service: 'payments/refunds', via: 'observability.backend', admitted: false }] });
  await settle();
  const ask = el.querySelector('[data-ask="payments/refunds"]')!;
  expect(ask.textContent).toContain('payments/refunds');
  const allow = ask.querySelector('button')!;
  expect(allow.textContent).toBe('Allow');
  expect(allow.getAttribute('data-act')).toBe('draft-publish:d1');
  expect(allow.disabled).toBe(false);
  const none = show({ svc: 'quiet', sends: [] });
  await settle();
  expect(none.querySelector('section')).toBeNull();
});
