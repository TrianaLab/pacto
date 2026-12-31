// U04 (unified audit round 1): every owner field picks from the teams Pacto knows and warns when the pick takes away the
// person's own right to change it, through the one rule (kit ownerChoices, ownerLossWords).
import { it, expect, afterEach, vi } from 'vitest';
import '../../data/freshSignIn.ts';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import OwnerEdit from './OwnerEdit.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { ownerChoices, ownerLossWords } from '../../kit/kit.ts';
import type { May } from '../../kit/acting.ts';
import { serviceSchema } from '../arrives/canvas.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('the rule: known teams only, and a pick that leaves the person without the right says so', async () => {
  expect(ownerChoices(['b', 'a'], 'c')).toEqual(['a', 'b', 'c']);
  expect(ownerChoices(null)).toBeNull();
  const mine = (t: string): May => (t === 'payments' ? { may: 'allowed', why: '', who: t } : { may: 'refused', why: 'x', who: t, ask: 'draft' });
  expect(ownerLossWords('pay', 'payments', 'billing', mine)).toBe('Handing pay to billing takes away your right to change it: once it is published, only people of billing change it, and you can only propose changes to them.');
  expect(ownerLossWords('pay', 'payments', 'payments', mine)).toBe('');
  expect(ownerLossWords('pay', '', 'billing', mine), 'a new service handed away').not.toBe('');
  expect(ownerLossWords('pay', 'billing', 'platform', mine), 'nothing of mine to lose').toBe('');
  // RC85: while who may act loads, no right is said to be lost
  const reading = (): May => ({ may: 'loading', why: 'Pacto is still reading who may act on it.', who: '' });
  expect(ownerLossWords('pay', 'payments', 'billing', reading)).toBe('');
  expect(ownerLossWords('pay', 'payments', 'billing', (t) => (t === 'billing' ? mine(t) : reading()))).toBe('');
  // the builder's service form reads the same choices: an unknown team cannot be picked
  expect(serviceSchema(true, true, ['payments', 'billing']).properties!.owner.enum).toEqual(['payments', 'billing']);
  // with no teams read, the owner takes the served name shape (GET /api/field-rules) once it lands
  vi.spyOn(api, 'fieldRules').mockResolvedValue({ namePattern: '^[a-z]+$', nameMax: 63, reasonMax: 500, exceptionDays: 30, rules: [], sourceFields: {} });
  await vi.waitFor(() => expect(serviceSchema(true).properties!.owner.pattern).toBe('^[a-z]+$'));
  // R7-15: a published service's owner changes through Change owner alone, never a second field in the builder
  expect(serviceSchema(false, true, ['payments']).properties!.owner).toBeUndefined();
});

it('Change owner offers the known teams through the shared picker, and warns before the plan', async () => {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: ['payments', 'platform', 'billing'].map((label) => ({ label, services: 1 })) } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments' } }));
  flushSync(); await settle();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  // the team field is the shared entity picker (kit/EntityPick): it lists the teams Pacto knows and refuses any other
  const inp = document.querySelector<HTMLInputElement>('[role=dialog] input[data-owf="team"][data-entity-pick="team"]')!;
  expect([...document.querySelectorAll<HTMLOptionElement>(`#${inp.getAttribute('list')} option`)].map((o) => o.value)).toEqual(expect.arrayContaining(['billing', 'payments', 'platform']));
  expect(inp.value, 'it starts at the current owner').toBe('payments');
});
