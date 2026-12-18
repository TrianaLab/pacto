// Pending drafts beside their object (#600 M15l services P8): the page a Needs-you draft row opens names the draft, with
// the same Review and publish and Withdraw.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import PendingDrafts from './PendingDrafts.svelte';
import { draftNeeds } from '../data/api/drafts.ts';
import { forget } from '../data/core.ts';
import { api } from '../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const d = (id: string, kind: string, name: string) => ({ id, kind, name, author: 'agent-1', actorClass: 'agent', authorSource: 'token', createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-20T00:00:00Z' });
const list = { asOf: '2026-12-10T00:00:00Z', hidden: 0, drafts: [d('d1', 'service', 'pay'), d('d2', 'golden-path', 'http'), d('d3', 'policy', 'prod-gate')] };

it('lists the drafts of its object with Review and publish and Withdraw, and Build the kinds no page has', async () => {
  vi.spyOn(api, 'blockDrafts').mockResolvedValue(list as never);
  const a = document.createElement('div'), b = document.createElement('div'); document.body.append(a, b);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }), mount(PendingDrafts, { target: b, props: { build: true } }));
  await settle();
  expect([...a.querySelectorAll('[data-act]')].map((x) => x.getAttribute('data-act'))).toEqual(['draft-publish:d1', 'draft-withdraw:d1']);
  expect([...b.querySelectorAll('[data-act^="draft-publish:"]')].map((x) => x.getAttribute('data-act'))).toEqual(['draft-publish:d3']);
  // the Needs-you row opens the page that lists it
  expect(draftNeeds(list as never).map((n) => n.href)).toEqual(['#/services/pay', '#/build/golden-paths/http', '#/build']);
});

it('draws nothing when nothing is pending or the drafts cannot be read', async () => {
  vi.spyOn(api, 'blockDrafts').mockRejectedValue(new Error('404'));
  const a = document.createElement('div'); document.body.append(a);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }));
  await settle();
  expect(a.querySelector('.pend-drafts')).toBeNull();
});

it('names an agent author as the agent, never its raw service account', async () => {
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ ...list, drafts: [{ ...d('d1', 'service', 'pay'), author: 'system:serviceaccount:agents:pay-agent' }] } as never);
  const a = document.createElement('div'); document.body.append(a);
  apps.push(mount(PendingDrafts, { target: a, props: { kind: 'service', name: 'pay' } }));
  await settle();
  expect(a.textContent).toContain('planned by pay-agent (agent)');
  expect(a.textContent).not.toContain('system:serviceaccount');
});
