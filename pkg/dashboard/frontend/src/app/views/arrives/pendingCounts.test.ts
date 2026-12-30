import { session } from '../../../lib/session.svelte.ts';
import { onTestFinished } from 'vitest';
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
import { mapOf, edLoad, edSave, edSaveCode, edDeleteEnv, edRenameEnv, edMaxLifetime, edRenameLadder, type PlatformMap } from '../../data/api/arrives.ts';
import AvailEdit from './AvailEdit.svelte';
import { route as resolve, type Route } from '../../router.ts';
import { catalogParts, waitingOfferings, pendingRows } from '../../data/builder/catalog.ts';
import { readPending } from '../../data/builder/drafts.ts';
import { write, resetPending } from '../../data/write.ts';
import ViewOfferings from '../offerings/ViewOfferings.svelte';
import { paletteOf } from './canvas.ts';
import { serveFacts, scopeKey } from '../../data/facts.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear()); resetPending(); forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const meta = { asOf: '2026-12-05T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages',
    segments: [{ from: 'dev', to: 'prod', stages: 1, gates: [{ type: 'check', rule: 'The contract check passes', state: 'clear', stages: 1, group: 'services' }] }] }] };
const num = (s: string | null | undefined) => Number(/\d+/.exec(s ?? '')?.[0] ?? NaN);

it('the platform map draft: the bar, the drawer\'s heading and rows and Send say one figure (R11-07)', async () => {
  const map = mapOf(ENV as never) as NonNullable<PlatformMap>;
  // one draft that changes three objects, one of them in two fields
  const d = edLoad(map);
  edRenameEnv(d, 'dev', 'develop');
  edRenameLadder(d, 'web', 'website');
  edMaxLifetime(d, '7d');
  edSave(d);
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(ENV as never);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [], ...meta } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [], hidden: 0, ...meta } as never);
  vi.spyOn(api, 'blockPlan').mockImplementation(() => new Promise(() => {}));
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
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
  expect(send, 'the drawer draws its Send').not.toBeNull();
  expect(num(send!.textContent), `Send says the figure: ${send!.textContent}`).toBe(n);
});

it('the proposals waiting for review: Offerings, the Add list and Build\'s Pending drafts read one list (R11-07, R10-07)', async () => {
  // R17-06 (RC46): what waits to be offered is shown on Offerings to the team that offers it
  const wasSession = session.data; session.data = { ...(wasSession ?? {}), self: { ...(wasSession?.self ?? {}), teams: ['platform'] } } as typeof session.data; onTestFinished(() => { session.data = wasSession; });
  const dr = (id: string, kind: string, name: string) => ({ id, kind, name, author: 'agent-1', actorClass: 'agent', authorSource: 'token', intentDigest: 'sha256:a', createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-20T00:00:00Z' });
  // redis runs already (found) and is proposed; postgresql is proposed only; payments-webhooks is a service's draft
  const list = { ...meta, hidden: 0, drafts: [dr('d1', 'offering', 'redis'), dr('d2', 'offering', 'postgresql'), dr('d3', 'service', 'payments-webhooks')] };
  const redis = { n: 'redis', key: 'offering:redis', v: '', prov: 'inferred', pub: '', src: '', xrd: false, cat: 'cache', fam: 'kv', summary: '' };
  const cat = { offerings: [redis], golden: [], offTotal: 1, ifaces: [] } as never;
  vi.spyOn(api, 'blockDrafts').mockResolvedValue(list as never);
  // this tab asked to publish memcached: it waits for team platform in the write path's registry, not in the drafts read yet
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
  vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'reg/memcached:0.1.0-draft.1', draft: true } as never);
  expect((await write('blockPublish', { kind: 'offering', name: 'memcached', intentDigest: 'd' } as never)).pending?.state).toBe('waits');
  // the builder's real input: the one drafts read, then the catalog's waiting list (ServiceBuilder's palette)
  const l = await readPending();
  const pal = paletteOf([redis] as never, [], waitingOfferings(l)).filter((x) => x.group === 'Waiting for review').map((x) => x.label).sort();
  // Build's catalog (BuildCatalog's catalogParts over the same read)
  const pend = pendingRows(waitingOfferings(l), new Set(catalogParts(cat, l)!.offered.map((o) => o.n))).map((x) => x.n).sort();
  expect(pend, 'Build').toEqual(['memcached', 'postgresql', 'redis']);
  expect(pal, 'the Add list lists what Build lists').toEqual(pend);
  // the found redis is listed once, under Waiting for review, never also as a found offering
  expect(paletteOf([redis] as never, [], waitingOfferings(l)).filter((x) => x.label === 'redis')).toHaveLength(1);
  // the consumer Offerings page, mounted: its Waiting to be offered rows are the server's drafts (the served drafts.pending,
  // its figure their total) and this tab's publish the server holds no draft for yet is named apart, on its way: together
  // the same list the Add list and Build read. R14-08 (RC46): Build's figure is the served count of the server's drafts only;
  // this tab's memcached publish the server lists no draft for yet is named apart, under Sent, never counted
  const D = (rows: string[]) => ({ total: rows.length, known: true, rows, unit: 'draft' });
  serveFacts({ [scopeKey('drafts.pending', { object: 'offering' })]: D(['d1 offering redis', 'd2 offering postgresql']), [scopeKey('drafts.pending', { object: 'golden-path,offering' })]: D(['d1 offering redis', 'd2 offering postgresql']), [scopeKey('drafts.pending', { object: 'golden-path' })]: D([]), 'drafts.pending': D(['d1 offering redis', 'd2 offering postgresql']) });
  const o = document.createElement('div'); document.body.append(o);
  apps.push(mount(ViewOfferings, { target: o, props: { catalog: cat, route: { path: '/offerings', seg: ['offerings'], query: new URLSearchParams() } } }));
  await settle();
  const sec = o.querySelector('[data-pending-list="offering"]')!;
  expect(sec, 'Offerings lists what waits').not.toBeNull();
  const rows = [...sec.querySelectorAll('[data-pending]')].map((x) => x.getAttribute('data-pending')!);
  expect(rows.sort(), 'Offerings rows').toEqual(['postgresql', 'redis']);
  expect(sec.querySelector('[data-fig-value]'), 'one figure, one place: the count waiting is Build\'s, never Offerings\'').toBeNull();
  expect(o.querySelector('[data-on-way="offering"]')?.textContent, 'the publish on its way').toMatch(/memcached/);
  expect([...rows, 'memcached'].sort(), 'Offerings lists what the Add list lists').toEqual(pal);
  // Build's Pending drafts: its figure is the rows it lists; the service's draft is named elsewhere, never counted
  const b = document.createElement('div'); document.body.append(b);
  apps.push(mount(PendingDrafts, { target: b, props: { build: true } }));
  await settle();
  const shown = b.querySelectorAll('[data-draft]').length;
  expect(num(b.querySelector('[data-pd-count]')!.getAttribute('data-pd-count')), 'the figure heads exactly the rows it counts').toBe(shown);
  expect([...b.querySelectorAll('[data-draft-sent]')].map((x) => x.textContent).join(' '), 'the send on its way is listed apart').toMatch(/memcached/);
  expect(b.querySelector('[data-pd-elsewhere]')!.textContent).toMatch(/payments-webhooks/);
});

// RC46 (R11-07): the map's one planned change (data/builder/mapPlan) on every surface that counts it: the bar, the gate
// panel and the availability chips read one figure, also once an environment is retired and once Code holds the draft
it('the platform map draft: the bar, the gate panel and the availability chips say one figure, retired environment and Code included', async () => {
  const ENV3 = { ...ENV, environmentNames: ['dev', 'prod', 'sandbox'], environments: [{ environment: 'sandbox', targets: [] }] };
  const map = mapOf(ENV3 as never) as NonNullable<PlatformMap>;
  const d = edLoad(map);
  const sb = map.rungs.find((r) => r.name === 'sandbox')!;
  expect(sb, 'the published map holds sandbox').toBeTruthy();
  edDeleteEnv(d, sb.id);
  edRenameLadder(d, 'web', 'website');
  edSave(d);
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta } as never);
  vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue(ENV3 as never);
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [], ...meta } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [], ...meta } as never);
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [], hidden: 0, ...meta } as never);
  vi.spyOn(api, 'blockPlan').mockImplementation(() => new Promise(() => {}));
  const f = document.createElement('div'), g = document.createElement('div'), h = document.createElement('div'); document.body.append(f, g, h);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  location.hash = '#/build/path?focus=' + encodeURIComponent('env:prod/gate:web:dev>prod');
  const r = resolve(location.hash); if (r.kind !== 'area') throw new Error('area');
  apps.push(mount(AreaPage, { target: g, props: { pages, route: r.route as Route, map, cat: null } }));
  apps.push(mount(AvailEdit, { target: h, props: { name: 'redis', map, cat: null } }));
  await settle();
  await vi.waitFor(() => expect(g.querySelector('[data-gopen="web|check"]')).not.toBeNull());
  g.querySelector<HTMLButtonElement>('[data-gopen="web|check"]')!.click(); await settle();
  const figs = () => ({
    bar: Number(document.querySelector('[data-bk-bar]')?.getAttribute('data-bk-bar')),
    gate: Number(g.querySelector('[data-map-pending]')?.getAttribute('data-map-pending')),
    chips: Number(h.querySelector('[data-map-pending]')?.getAttribute('data-map-pending')),
  });
  const a = figs();
  // the rename and the retired sandbox with its placement: more than the rename alone
  expect(a.bar, 'the bar counts the retired environment').toBeGreaterThan(1);
  expect(a, 'the gate panel and the chips count what the bar counts').toEqual({ bar: a.bar, gate: a.bar, chips: a.bar });
  // Code holds the draft now: every surface counts the typed text's change alike
  edSaveCode('environments: []\n'); await settle();
  const b = figs();
  expect(b, 'with Code').toEqual({ bar: b.bar, gate: b.bar, chips: b.bar });
});
