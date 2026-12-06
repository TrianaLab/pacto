// Edit owner plans the service's next version with only what changed: a team reassigned, a contact route added or
// removed, the whole list dropped when emptied (#600 M13c2).
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import OwnerEdit from './OwnerEdit.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const set = (el: HTMLInputElement | HTMLSelectElement, v: string) => { el.value = v; el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true })); };

it('reassigns the owner and changes its contact routes as a plan of the next version', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', declarations: 'service:\n  owner:\n    team: billing\n', intentDigest: 'sha256:o', refusals: [] } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(OwnerEdit, { target: g, props: { svc: 'pay', team: 'payments', contacts: [{ type: 'email', value: 'pay@acme.io', purpose: '' }] } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  expect(q<HTMLButtonElement>('[data-owplan]').disabled).toBe(true);
  set(q<HTMLInputElement>('[data-owf="team"]'), 'billing');
  q<HTMLButtonElement>('[data-owadd]').click(); flushSync();
  set(q<HTMLInputElement>('[data-owc="value:1"]'), '#billing');
  set(q<HTMLSelectElement>('[data-owc="purpose:1"]'), 'oncall');
  q<HTMLButtonElement>('[data-owplan]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'service', name: 'pay', edit: { 'service.owner.team': 'billing', 'service.owner.contacts': [{ type: 'email', value: 'pay@acme.io' }, { type: 'chat', value: '#billing', purpose: 'oncall' }] } });
  expect(q('pre.code').textContent).toContain('team: billing');
  q<HTMLButtonElement>('[data-owrm="0"]').click(); q<HTMLButtonElement>('[data-owrm="0"]').click(); set(q<HTMLInputElement>('[data-owf="team"]'), 'payments'); flushSync();
  q<HTMLButtonElement>('[data-owplan]').click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'service', name: 'pay', edit: { 'service.owner.contacts': null } });
});
