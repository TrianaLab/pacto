// R12-08 (RC88): the connect wizard's done page never loops. A publish lands, the page moves to its done address (a hash
// replace, as the router does), and the done step renders its result with no effect_update_depth_exceeded.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewConnect from './ViewConnect.svelte';
import { route } from '../../router.ts';
import { api } from '../../../lib/api.ts';
import type { Route } from '../../router.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
// R15-forms: the field check answers after CHECK_MS, so a settle waits it out
const settle = async () => { for (let i = 0; i < 20; i++) { await tick(); await new Promise((ok) => setTimeout(ok, 0)); } await new Promise((ok) => setTimeout(ok, 300)); for (let i = 0; i < 5; i++) { await tick(); await new Promise((ok) => setTimeout(ok, 0)); } flushSync(); };
const src0 = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'eu-prod' }, clusters: [] }, caps: null };

it('R12-08: publish then the done address renders the result, never an update-depth loop', async () => {
  const errs: string[] = [];
  vi.spyOn(console, 'error').mockImplementation((...a: unknown[]) => { errs.push(a.map(String).join(' ')); });
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: 'x', refusals: [], intentDigest: 'sha256:abc' } as never);
  let published = false;
  vi.spyOn(api, 'blockPublish').mockImplementation(async () => { published = true; return { ref: 'oci://r/sources/argo:1@sha256:def' } as never; });
  vi.spyOn(api, 'blockList').mockImplementation(async () => { return { blocks: published ? [{ name: 'argo', kind: 'source', ref: 'oci://r/sources/argo:1@sha256:def' }] : [] } as never; });
  const at = (h: string) => { const r = route(h); if (r.kind !== 'area') throw new Error('no area'); return r.route as Route; };
  location.hash = '#/sources/connect?kind=argocd&step=3&ep=https://argo.example&scl=eu-prod&sns=payments';
  const props = $state({ src: src0 as never, route: at(location.hash) });
  const onHash = () => { props.route = at(location.hash); };
  window.addEventListener('hashchange', onHash);
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props }));
  await settle();
  const pub = document.querySelector<HTMLButtonElement>('[data-cf-publish]')!;
  expect(pub.disabled).toBe(false);
  pub.click();
  for (let i = 0; i < 30 && !location.hash.includes('step=done'); i++) { await new Promise((ok) => setTimeout(ok, 200)); }
  await settle();
  window.removeEventListener('hashchange', onHash);
  expect(errs.filter((e) => e.includes('effect_update_depth_exceeded'))).toEqual([]);
  expect(location.hash).toContain('step=done');
  expect(g.querySelector('[data-cf-result]')?.textContent).toContain('argo');
}, 20000);

import { session } from '../../../lib/session.svelte.ts';
it('R12-08: a connection proposed to team platform lands on its done page once, with no loop and no stray-key banner', async () => {
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['team-payments'], kindOwners: { source: 'team-platform' } } as never;
  session.loaded = true;
  const errs: string[] = [];
  vi.spyOn(console, 'error').mockImplementation((...a: unknown[]) => { errs.push(a.map(String).join(' ')); });
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'source', declarations: 'x', refusals: [], intentDigest: 'sha256:abc' } as never);
  vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ kind: 'source', declarations: 'x', refusals: [], intentDigest: 'sha256:abc' } as never);
  let asked = false;
  vi.spyOn(api, 'blockDraftAsk').mockImplementation(async () => { asked = true; return { id: 'd1' } as never; });
  vi.spyOn(api, 'blockDrafts').mockImplementation(async () => ({ drafts: asked ? [{ id: 'd1', kind: 'source', name: 'argo' }] : [] }) as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  const at = (h: string) => { const r = route(h); if (r.kind !== 'area') throw new Error('no area'); return r.route as Route; };
  location.hash = '#/sources/connect?kind=argocd&step=3&ep=https://argo.example&scl=eu-prod&sns=payments';
  const props = $state({ src: src0 as never, route: at(location.hash) });
  const onHash = () => { props.route = at(location.hash); };
  window.addEventListener('hashchange', onHash);
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(ViewConnect, { target: g, props }));
  await settle();
  const pub = document.querySelector<HTMLButtonElement>('[data-cf-publish]')!;
  expect(pub.textContent).toMatch(/team platform/i);
  pub.click();
  for (let i = 0; i < 30 && !location.hash.includes('step=done'); i++) { await new Promise((ok) => setTimeout(ok, 200)); }
  await settle();
  window.removeEventListener('hashchange', onHash);
  session.data = null;
  expect(errs.filter((e) => e.includes('effect_update_depth_exceeded'))).toEqual([]);
  expect(location.hash).toContain('step=done');
  expect(g.querySelector('[data-cf-result]')?.textContent).toContain('waits in team platform');
  // the done address names only what the done step reads: no key the page leaves unread
  const keys = [...new URLSearchParams(location.hash.split('?')[1]).keys()].sort();
  expect(keys).toEqual(['draft', 'kind', 'name', 'ref', 'scl', 'sns', 'step', 'to']);
}, 20000);
