// R6-12 (RC50, RC02): a finding's Fix reviews in the one drawer, and a person off the service's team sends the fix to that
// team as a draft: the button says so, never Review and publish for a change that will not publish
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../Frame.svelte';
import FixFlow from './FixFlow.svelte';
import { ui } from '../ui.svelte.ts';
import { api } from '../../lib/api.ts';
import { session } from '../../lib/session.svelte.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); session.data = null; });
const settle = async () => { for (let i = 0; i < 20; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
const item = { category: 'out-of-range', code: 'OUT_OF_RANGE', entity: { label: 'orders-service', kind: 'service' }, service: 'orders-service', provider: { label: 'payments-api', kind: 'service' }, providerVersions: ['2.0.0'], accepts: '^1.0.0', owner: 'orders', label: 'x', reason: 'out of range', severity: 'error', summary: 's' };

it('a person off the owning team sends the fix to that team, in the drawer', async () => {
  session.data = { mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['team-payments'] } as never;
  session.loaded = true;
  vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ kind: 'service', name: 'orders-service', declarations: 'x', refusals: [], intentDigest: 'sha256:i' } as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'orders-service', declarations: 'x', refusals: [], intentDigest: 'sha256:i' } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'val@example.com', name: 'val' }, level: 'team', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(FixFlow, { target: g, props: { it: item as never } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-fix]')!.click(); await settle();
  expect((ui.dialog as { slide?: boolean } | null)?.slide, 'the one drawer, never a centred modal').toBe(true);
  document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.click(); await settle();
  const pub = document.querySelector('[role=dialog] [data-cf-publish]')!.textContent!;
  expect(pub).toContain('Send to team orders for review');
  expect(document.querySelector('[role=dialog] [data-cf-who]')!.textContent).toContain('Team orders');
});
