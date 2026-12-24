// RC46 (R11-07, R10-07, R9-10): one set of drafts, every surface that counts them, each through its own real code. The
// platform map's unsaved changes: the Build bar, Review and publish's drawer (its heading and its rows) and its Send button
// say one figure. The proposals waiting for review: Offerings' Waiting for review (catalogParts) and the builder's Add list
// (paletteOf) list the same names; Build's Pending drafts counts only the drafts it lists.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import AreaPage from '../../testdata/AreaPage.svelte';
import PendingDrafts from '../../kit/PendingDrafts.svelte';
import { pages } from './index.ts';
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { mapOf, edLoad, edSave, edRenameEnv, edMaxLifetime, edRenameLadder, type PlatformMap } from '../../data/api/arrives.ts';
import { route as resolve, type Route } from '../../router.ts';
import { catalogParts } from '../../data/builder/catalog.ts';
import { paletteOf } from './canvas.ts';
import { pendingAt, localAt } from '../../data/builder/drafts.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear()); forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const meta = { asOf: '2026-12-05T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages',
    segments: [{ from: 'dev', to: 'prod', stages: 1, gates: [{ type: 'check', rule: 'The contract check passes', state: 'clear', stages: 1 }] }] }] };
const num = (s: string | null | undefined) => Number(/\d+/.exec(s ?? '')?.[0] ?? NaN);

it('the platform map draft: the bar, the drawer\'s heading and rows and Send say one figure (R11-07)', async () => {
  const map = mapOf(ENV as never) as NonNullable<PlatformMap>;
  // one draft that changes three objects, one of them in two fields
  const d = edLoad(map);
  expect(edRenameEnv(d, 'dev', 'develop')).toBeNull();
  expect(edRenameLadder(d, 'web', 'website')).toBeNull();
  expect(edMaxLifetime(d, '7d')).toBeNull();
  edSave(d);
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(ENV as never);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [], ...meta } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [], hidden: 0, ...meta } as never);
  vi.spyOn(api, 'blockPlan').mockImplementation(() => new Promise(() => {}));
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  location.hash = '#/build/path';
  const r = resolve(location.hash); if (r.kind !== 'area') throw new Error('area');
  apps.push(mount(AreaPage, { target: g, props: { pages, route: r.route as Route, map, cat: null } }));
  await settle();
  const bar = document.querySelector('[data-bk-bar]');
  expect(bar, 'the bar draws the draft').not.toBeNull();
  const n = Number(bar!.getAttribute('data-bk-bar'));
  expect(n).toBeGreaterThan(0);
  document.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  const drawer = document.querySelector('[data-cf-drawer]')!;
  expect(drawer, 'Review and publish opens its drawer').not.toBeNull();
  expect(Number(drawer.querySelector('[data-cf-n]')!.getAttribute('data-cf-n')), 'the drawer heading').toBe(n);
  expect(drawer.querySelectorAll('[data-cf-obj]').length, 'one row per object').toBe(n);
  const send = drawer.querySelector('[data-cf-publish]');
  if (send && /\d/.test(send.textContent ?? '')) expect(num(send.textContent), 'Send').toBe(n);
});

it('the proposals waiting for review: Offerings, the Add list and Build\'s Pending drafts read one list (R11-07, R10-07)', async () => {
  const dr = (id: string, kind: string, name: string) => ({ id, kind, name, author: 'agent-1', actorClass: 'agent', authorSource: 'token', intentDigest: 'sha256:a', createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-20T00:00:00Z' });
  // redis runs already (found) and is proposed; postgresql is proposed only; payments-webhooks is a service's draft
  const list = { ...meta, hidden: 0, drafts: [dr('d1', 'offering', 'redis'), dr('d2', 'offering', 'postgresql'), dr('d3', 'service', 'payments-webhooks')] };
  const redis = { n: 'redis', key: 'offering:redis', v: '', prov: 'inferred', pub: '', src: '', xrd: false, cat: 'cache', fam: 'kv', summary: '' };
  const cat = { offerings: [redis], golden: [], offTotal: 1 } as never;
  const parts = catalogParts(cat, list as never)!;
  const waiting = new Map(list.drafts.filter((x) => x.kind === 'offering').map((x) => [x.name, 'waits for team platform']));
  const pal = paletteOf([redis] as never, [], waiting).filter((x) => x.group === 'Waiting for review').map((x) => x.label).sort();
  expect(parts.pending.total, 'Offerings').toBe(2);
  expect(pal, 'the Add list lists what Offerings counts').toEqual(parts.pending.rows.map((x) => x.n).sort());
  // the found redis is listed once, under Waiting for review, never also as a found offering
  expect(paletteOf([redis] as never, [], waiting).filter((x) => x.label === 'redis')).toHaveLength(1);
  // Build's Pending drafts: its figure is the rows it lists; the service's draft is named elsewhere, never counted
  vi.spyOn(api, 'blockDrafts').mockResolvedValue(list as never);
  const b = document.createElement('div'); document.body.append(b);
  apps.push(mount(PendingDrafts, { target: b, props: { build: true } }));
  await settle();
  const shown = b.querySelectorAll('[data-draft]').length + b.querySelectorAll('[data-draft-local]').length;
  expect(num(b.querySelector('[data-pd-count]')!.getAttribute('data-pd-count'))).toBe(shown);
  expect(pendingAt(list as never, { build: true }, localAt({ build: true }))!.total).toBe(shown);
  expect(b.querySelector('[data-pd-elsewhere]')!.textContent).toMatch(/payments-webhooks/);
});
