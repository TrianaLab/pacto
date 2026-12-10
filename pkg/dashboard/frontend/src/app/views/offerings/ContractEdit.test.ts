// Edit on an offering or golden path plans its next version with only what changed: a summary rewritten or dropped,
// an owner team reassigned (#600 M13c2).
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import ContractEdit from './ContractEdit.svelte';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const set = (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); };

it('plans the next version of an offering with the summary and owner that changed', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: 'service:\n  summary: Managed Postgres\n', intentDigest: 'sha256:c', refusals: [] } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(ContractEdit, { target: g, props: { kind: 'offering', name: 'postgresql', summary: 'Postgres', team: 'data' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-ceedit="offering:postgresql"]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  expect(q<HTMLInputElement>('[data-cef="summary"]').value).toBe('Postgres');
  expect(q<HTMLButtonElement>('[data-ceplan]').disabled).toBe(true);
  set(q<HTMLInputElement>('[data-cef="summary"]'), 'Managed Postgres');
  set(q<HTMLInputElement>('[data-cef="team"]'), 'platform');
  flushSync(); q<HTMLButtonElement>('[data-ceplan]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'service.summary': 'Managed Postgres', 'service.owner.team': 'platform' } });
  expect(q('pre.code').textContent).toContain('Managed Postgres');
  set(q<HTMLInputElement>('[data-cef="summary"]'), ''); set(q<HTMLInputElement>('[data-cef="team"]'), 'data');
  flushSync(); q<HTMLButtonElement>('[data-ceplan]').click(); await settle();
  expect(plan).toHaveBeenLastCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'service.summary': null } });
});

it('never prefills the owner team with the sentence the list says when several owners claim it', async () => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(ContractEdit, { target: g, props: { kind: 'offering', name: 'postgresql', summary: 'Postgres', team: '2 owners claim it' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-ceedit="offering:postgresql"]')!.click(); await settle();
  expect(document.querySelector<HTMLInputElement>('[role=dialog] [data-cef="team"]')!.value).toBe('');
});

it('publishes the reviewed plan of the next version by its intent digest, signed as you (#600 M15l D2)', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', declarations: 'service:\n  summary: Managed Postgres\n', intentDigest: 'sha256:c', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/postgresql:17.1.0', draft: false } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(ContractEdit, { target: g, props: { kind: 'offering', name: 'postgresql', summary: 'Postgres', team: 'data' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-ceedit="offering:postgresql"]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
  expect(q('label:nth-child(2) span').textContent).toBe('Owner (team)');
  set(q<HTMLInputElement>('[data-cef="summary"]'), 'Managed Postgres'); flushSync();
  q<HTMLButtonElement>('[data-ceplan]').click(); await settle();
  q<HTMLButtonElement>('[data-cepub]').click(); await settle();
  expect(pub).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'service.summary': 'Managed Postgres' }, intentDigest: 'sha256:c' });
  expect(q('[role=status]').textContent).toContain('Published oci://r/postgresql:17.1.0');
});
