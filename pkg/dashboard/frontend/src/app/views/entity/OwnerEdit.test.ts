// Change owner plans the next version with only what changed: a team reassigned, a contact route added or removed, the
// whole list dropped when emptied, a summary rewritten (#600 M13c2), and publishes the plan it showed (M15l services P1/P2/P9).
import { it, expect, afterEach, vi } from 'vitest';
import '../../data/freshSignIn.ts'; // loaded already, as after the first publish
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import OwnerEdit from './OwnerEdit.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
// a macrotask too: a publish loads the fresh sign-in (data/freshSignIn.ts) lazily first
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
// the owner team is judged by the server's entity rule (POST /api/field-check, EntityPick) after CHECK_MS
const checked = () => checksIdle();
const frame = (f: HTMLElement) => mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } });
const set = (el: HTMLInputElement | HTMLSelectElement, v: string) => { el.value = v; el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true })); };

it('reassigns the owner and changes its contact routes as a plan of the next version', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', declarations: 'service:\n  owner:\n    team: billing\n', intentDigest: 'sha256:o', refusals: [] } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments', contacts: [{ type: 'email', value: 'pay@acme.io', purpose: '' }] } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  expect(q<HTMLButtonElement>('[data-cf-review]').disabled).toBe(true);
  set(q<HTMLInputElement>('[data-owf="team"]'), 'billing');
  q<HTMLButtonElement>('[data-owadd]').click(); flushSync();
  set(q<HTMLInputElement>('[data-owc="value:1"]'), '#billing');
  set(q<HTMLSelectElement>('[data-owc="purpose:1"]'), 'oncall');
  await checked(); q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'service', name: 'pay', edit: { 'service.owner.team': 'billing', 'service.owner.contacts': [{ type: 'email', value: 'pay@acme.io' }, { type: 'chat', value: '#billing', purpose: 'oncall' }] } });
  expect(q('pre.code').textContent).toContain('team: billing');
  // Review and publish says the change in plain sentences; Keep editing goes back to the form
  expect([...document.querySelectorAll('[role=dialog] .cf-sents .t1')].map((e) => e.textContent)).toEqual(['Owner: team payments → team billing', 'Contact routes: 1 route → 2 routes']);
  q<HTMLButtonElement>('[data-cf-keep]').click(); flushSync();
  q<HTMLButtonElement>('[data-owrm="0"]').click(); q<HTMLButtonElement>('[data-owrm="0"]').click(); set(q<HTMLInputElement>('[data-owf="team"]'), 'payments'); flushSync();
  await checked(); q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'service', name: 'pay', edit: { 'service.owner.contacts': null } });
});

it('publishes the plan it showed, signed as you or saved as a draft, as Deprecate does', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', declarations: 'service:\n  owner:\n    team: billing\n', intentDigest: 'sha256:o', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'pay:1.1.0', draft: true } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(frame(f), mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments', contacts: [] } }));
  flushSync();
  const btn = g.querySelector<HTMLButtonElement>('[data-owedit="service:pay"]')!;
  expect(btn.textContent).toBe('Change owner');
  btn.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  expect(q('[data-cf-publish]'), 'nothing publishes before a plan').toBeNull();
  set(q<HTMLInputElement>('[data-owf="team"]')!, 'billing'); flushSync();
  await checked(); q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
  expect(pub).toHaveBeenCalledWith({ kind: 'service', name: 'pay', edit: { 'service.owner.team': 'billing' }, intentDigest: 'sha256:o' });
  expect(q('[role=status]')!.textContent).toContain('Saved pay:1.1.0 as a draft');
});

it('changes the summary and owner of an offering through the same dialog, never prefilling a sentence as the team', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: 'service:\n  summary: Managed Postgres\n', intentDigest: 'sha256:c', refusals: [] } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(frame(f), mount(OwnerEdit, { target: g, props: { kind: 'offering', name: 'postgresql', summary: 'Postgres', team: '2 owners claim it' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-owedit="offering:postgresql"]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  expect(q<HTMLInputElement>('[data-owf="team"]').value).toBe('');
  expect(q('[data-owadd]'), 'contacts a page did not read stay as declared').toBeNull();
  set(q<HTMLInputElement>('[data-owf="summary"]'), 'Managed Postgres');
  set(q<HTMLInputElement>('[data-owf="team"]'), 'platform');
  flushSync(); await checked(); q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'service.summary': 'Managed Postgres', 'service.owner.team': 'platform' } });
});

// round 3 W15 (RC38): the team picker lists every team Pacto reads before anything is typed, and one click picks it
it('W15: lists the teams before typing and picks one with a click', async () => {
  forget();
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'owner', key: 'billing', label: 'billing', services: 1 }, { kind: 'owner', key: 'payments', label: 'payments', services: 2 }], total: 2 } as never);
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', declarations: '', intentDigest: 'sha256:o', refusals: [] } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(frame(f));
  apps.push(mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  const pick = document.querySelector<HTMLButtonElement>('[role=dialog] [data-owf-team="billing"]');
  expect(pick, 'the team list shows before anything is typed').not.toBeNull();
  pick!.click(); flushSync();
  document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ edit: { 'service.owner.team': 'billing' } }));
});

// R12-15 (RC83), the one close guard every dialog passes (Dialog.svelte, ui.svelte.ts closeDialog): a dialog with a pick or a
// typed value never closes silently on Close, Escape or the backdrop; it asks, Keep editing keeps every value, and only
// Discard closes it, so it opens again on what is published. A dialog with nothing entered closes at once.
it('R12-15: a dirty dialog asks before Close, Escape or the backdrop discard it', async () => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(frame(f));
  apps.push(mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments', contacts: [], summary: 'Pays', domain: 'money' } }));
  flushSync();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  // nothing entered: Close closes
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  q<HTMLButtonElement>('[data-dclose]')!.click(); await settle();
  expect(ui.dialog).toBeNull();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  expect(q('[data-owf-teams]')!.getAttribute('aria-labelledby'), 'the team chips have a label of their own').toBe('owf-teams-l');
  expect(q<HTMLInputElement>('[data-owf="domain"]')!.value, 'the domain is in the same form').toBe('money');
  // a chip pick alone is something entered (R11-14: Close dropped the pick silently)
  q<HTMLButtonElement>('[data-owf-team]')!.click(); await settle();
  q<HTMLButtonElement>('[data-dclose]')!.click(); await settle();
  expect(q('[data-dialog-ask]'), 'a pick asks before Close').not.toBeNull();
  q<HTMLButtonElement>('[data-dialog-keep]')!.click(); await settle();
  set(q<HTMLInputElement>('[data-owf="dri"]')!, 'ann@acme.io'); await settle();
  for (const close of [() => q<HTMLButtonElement>('[data-dclose]')!.click(), () => document.querySelector<HTMLElement>('.drawer-bg[data-dclose]')!.click(), () => window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))]) {
    close(); await settle();
    expect(ui.dialog, 'still open').not.toBeNull();
    expect(q('[data-dialog-ask]'), 'it asks').not.toBeNull();
    q<HTMLButtonElement>('[data-dialog-keep]')!.click(); await settle();
    expect(q<HTMLInputElement>('[data-owf="dri"]')!.value, 'Keep editing keeps the value').toBe('ann@acme.io');
  }
  q<HTMLButtonElement>('[data-dclose]')!.click(); await settle();
  q<HTMLButtonElement>('[data-dialog-discard]')!.click(); await settle();
  expect(ui.dialog).toBeNull();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  expect(q<HTMLInputElement>('[data-owf="dri"]')!.value, 'opened again on what is published').toBe('');
});
it('R12-15: a new domain is one planned change with the owner, and asks for the routes apart', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', declarations: 'x', intentDigest: 'sha256:o', refusals: [] } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(frame(f));
  apps.push(mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments', contacts: [], summary: 'Pays', domain: 'money' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  set(q<HTMLInputElement>('[data-owf="domain"]'), 'billing');
  set(q<HTMLInputElement>('[data-owf="team"]'), 'billing'); await settle();
  await checked(); q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'service', name: 'pay', edit: { domain: 'billing', owner: 'billing' } }));
  vi.restoreAllMocks();
});

// R14-18 (RC64): the dialog is named for every field it edits, and names no step after publishing before anything changed
it('names every field it edits, and no next step before an edit', async () => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(frame(f));
  apps.push(mount(OwnerEdit, { target: g, props: { name: 'pay', team: 'payments', summary: 'pays', domain: 'payments', contacts: [] } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-owedit]')!.click(); await settle();
  expect(document.querySelector('[role=dialog] [data-ow-title]')!.textContent).toMatch(/^Change owner, summary, domain and contact routes /);
  expect(document.querySelector('[role=dialog]')!.textContent).not.toContain('Follow it in Delivery');
});
