// The conformance table's form column for the applier overlap row (pkg/block/testdata/conformance.yaml, #600 M15r):
// Connect plans the source block through the kernel, and a Flux source over a namespace an Argo CD source already claims
// shows the plan's ApplierOverlap refusal with its code, with no Publish.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewConnect from './ViewConnect.svelte';
import { route } from '../../router.ts';
import { api } from '../../../lib/api.ts';
import type { Route } from '../../router.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('shows the plan\'s ApplierOverlap refusal on Review and publish', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [{ code: 'ApplierOverlap', path: 'values.namespace', message: 'argocd already applies eu-prod/payments' }] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/sources/connect?kind=flux&step=3&scl=eu-prod&sns=payments');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'source' }));
  expect(g.querySelector('[data-refusal]')!.getAttribute('data-code')).toBe('ApplierOverlap');
  expect(g.querySelector('[data-srcpub]')).toBeNull();
});

it('opens Review and publish only once the choices pass: the stepper says why and the address stays on Choices (path coverage, root cause 2)', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/sources/connect?kind=argocd&step=3');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  expect(g.querySelector('[data-refusal]'), 'no refusal page for a step that cannot open').toBeNull();
  expect(g.querySelector('.pipe li.cur')!.textContent).toContain('Choices');
  const rev = [...g.querySelectorAll('.pipe li')].at(-1)!;
  expect(rev.querySelector('a')).toBeNull();
  expect(rev.querySelector('[aria-disabled=true]')!.getAttribute('title')).toMatch(/^Fix this before you continue: /);
  expect(g.querySelector('[data-next]')!.getAttribute('aria-disabled')).toBe('true');
});

it('says what an endpoint needs in words and keeps the refusal code in data-code (raw-code, path coverage)', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: '', refusals: [] } as never);
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };
  const r = route('#/sources/connect?kind=opencost&step=2&ep=ftp://nope');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props: { src: src as never, route: r.route as Route } }));
  await settle();
  const e = g.querySelector('#src-ep-e')!;
  expect(e.getAttribute('data-code')).toBe('ParameterOutOfRange');
  expect(e.textContent).toBe('Use an https:// URL.');
});
