// R6-12 (RC50, RC02): a finding's Fix reviews in the one drawer, and a person off the service's team sends the fix to that
// team as a draft: the button says so, never Review and publish for a change that will not publish
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../Frame.svelte';
import FixFlow from './FixFlow.svelte';
import { ui } from '../ui.svelte.ts';
import { api } from '../../lib/api.ts';
import { session } from '../../lib/session.svelte.ts';
import { teamKey } from '../../lib/team.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); session.data = null; });
const settle = async () => { for (let i = 0; i < 20; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
const item = { fixKey: 'range:orders-service', category: 'out-of-range', code: 'OUT_OF_RANGE', entity: { label: 'orders-service', kind: 'service' }, service: 'orders-service', provider: { label: 'payments-api', kind: 'service' }, providerVersions: ['2.0.0'], accepts: '^1.0.0', fixRange: '^1.0.0 || ^2.0.0', owner: 'orders', label: 'x', reason: 'out of range', severity: 'error', summary: 's' };

it('a person off the owning team sends the fix to that team, in the drawer', async () => {
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['team-payments'] } as never;
  session.loaded = true;
  vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ kind: 'service', name: 'orders-service', declarations: 'x', refusals: [], intentDigest: 'sha256:i' } as never);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'orders-service', declarations: 'x', refusals: [], intentDigest: 'sha256:i' } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'val@example.com', name: 'val' }, level: 'team', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(FixFlow, { target: g, props: { it: item as never } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-fix]')!.click(); await settle();
  expect((ui.dialog as { slide?: boolean } | null)?.slide, 'the one drawer, never a centred modal').toBe(true);
  document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.click(); await settle();
  const pub = document.querySelector('[role=dialog] [data-cf-publish]')!.textContent!;
  expect(pub).toContain('Send to team orders for review');
  expect(document.querySelector('[role=dialog] [data-cf-who]')!.textContent).toContain('Team orders');
});

// R9-05 (RC02): the one permission result decides the Fix before the flow opens: the owning team's person gets the filled
// one; a person off the team an unfilled one that drafts. R10-14 (Val): a view-only person gets no Fix at all, never a lone
// disabled one floating in the header: the page's one view-only line names who can and the ask
it('val (view-only): no Fix is drawn', async () => {
  session.data = { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] } as never;
  session.loaded = true;
  vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [] } as never);
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(FixFlow, { target: g, props: { it: item as never } }));
  await settle();
  expect(g.querySelector('[data-fix]')).toBeNull();
});
it.each([
  ['sam', ['team-orders'], 'publish', false, true],
  ['alice', ['team-payments'], 'draft', false, false],
] as const)('%s: the Fix is %s', async (who, groups, mode, disabled, primary) => {
  session.data = { self: { agent: false, teams: groups.map(teamKey) }, mode: 'shared', signedIn: true, user: `${who}@example.com`, groups } as never;
  session.loaded = true;
  vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [] } as never);
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(FixFlow, { target: g, props: { it: item as never } }));
  await settle();
  const b = g.querySelector<HTMLButtonElement>('[data-fix]')!;
  expect(b.dataset.fixMode).toBe(mode);
  expect(b.disabled).toBe(disabled);
  expect(b.classList.contains('primary')).toBe(primary);
  if (disabled) {
    const why = g.querySelector(`[id="${b.getAttribute('aria-describedby')}"]`)!;
    expect(why.textContent).toMatch(/view-only/);
    expect(why.querySelector('[data-who-can="orders"] [data-access-request]')).not.toBeNull();
  }
});
