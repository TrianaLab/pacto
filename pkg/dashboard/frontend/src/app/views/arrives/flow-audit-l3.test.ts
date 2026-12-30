// Flow audit round 1, lane L3 (Build, Settings, the cluster pages and the environment form): one test per behaviour.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewBuild from './ViewBuild.svelte';
import CreateMenu from './CreateMenu.svelte';
import ShareCatalog from './ShareCatalog.svelte';
import Frame from '../../Frame.svelte';
import ViewAddCluster from '../ops/ViewAddCluster.svelte';
import EnvCreate from '../delivery/EnvCreate.svelte';
import { route as parse, type Route } from '../../router.ts';
import { session } from '../../../lib/session.svelte.ts';
import { api } from '../../../lib/api.ts';
import { ui } from '../../ui.svelte.ts';
import { forget } from '../../data/core.ts';
import { DOOR_TITLE } from '../../kit/doors.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; session.data = null; ui.dialog = null; forget(); vi.restoreAllMocks(); });
// R15-forms: a form's field check (the server's rule) answers after CHECK_MS, so a settle waits it out
const settle = async () => { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } await checksIdle(); for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const at = (h: string) => { const r = parse(h); if (r.kind !== 'area') throw new Error('no area'); return r.route as Route; };
const pat = () => { session.data = { self: { agent: false, teams: ['orders'] }, mode: 'shared', signedIn: true, user: 'pat', name: 'Pat', groups: ['team-orders'] } as never; };
const frame = () => { const f = document.createElement('div'); document.body.append(f); apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } })); };

describe('Build home', () => {
  const build = async () => { vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [], total: 0 } as never); location.hash = '#/build'; apps.push(mount(ViewBuild, { target: document.body, props: { route: at('#/build'), map: { doc: { x: 1 }, rungs: [], ladders: [] } as never } })); await settle(); };

  it('C1: a person outside team platform reads, before any edit, that a platform change becomes a request', async () => {
    pat();
    await build();
    expect(document.querySelector('[data-build-asks]')!.textContent).toMatch(/^Team platform reviews what you change/);
  });

  it('C11, M11 and B12: a quiet Audit log about what Build publishes, and the way to share a catalog', async () => {
    await build();
    expect(document.querySelector('[data-createm]'), 'the three doors replace the Create menu on Build').toBeNull();
    expect(document.querySelector('[data-build-asks]')).toBeNull();
    expect(document.querySelector('.folds, details, [id^="audm-"]'), 'the Audit log section is drawn').not.toBeNull();
    expect(document.querySelector('[data-bk-share]')!.getAttribute('href')).toBe('#/build/registry?share=1');
  });
});

describe('the Create menu (C2)', () => {
  it('lists only what Build builds, under the names Build uses, and nothing that leaves Build', async () => {
    apps.push(mount(CreateMenu, { target: document.body })); flushSync();
    document.querySelector<HTMLButtonElement>('[data-createm]')!.click();
    await settle();
    const items = [...document.querySelectorAll('[role=menuitem] b')].map((b) => b.textContent);
    expect(items, 'the three doors, under the names Build uses').toEqual([DOOR_TITLE.service, DOOR_TITLE.platform, DOOR_TITLE.catalog]);
    for (const away of ['Connect a data source', 'Install a producer', 'Let agents act', 'Change settings', 'Create a service']) expect(items, away).not.toContain(away);
    for (const a of document.querySelectorAll<HTMLAnchorElement>('[role=menuitem]')) expect(a.getAttribute('href'), a.textContent!).toMatch(/^#\/build/);
  });
});

describe('Share a catalog (B12)', () => {
  it('gives the values another installation imports the same catalog with', async () => {
    frame();
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'catalog', name: 'starter', values: { ref: 'ghcr.io/trianalab/pacto/catalog:5.0.0', identity: 'https://github.com/trianalab/pacto/.github/workflows/release.yml@refs/tags/v5.0.0', issuer: 'https://token.actions.githubusercontent.com' } }] } as never);
    const g = document.createElement('div'); document.body.append(g);
    apps.push(mount(ShareCatalog, { target: g, props: { auto: true } }));
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.querySelector('h2')!.textContent).toBe('Share a catalog');
    expect(dlg.querySelector('[data-share="starter"]')!.textContent).toContain('ghcr.io/trianalab/pacto/catalog:5.0.0');
    expect(dlg.querySelector<HTMLButtonElement>('[data-share-copy="starter"]')!.disabled).toBe(false);
  });
  it('W40: lists the starter catalog under the name other pages use, even with no catalog block for it', async () => {
    frame();
    const { frame: fr } = await import('../../data/frame.svelte.ts');
    fr.version = '5.0.0';
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ kind: 'catalog', name: 'acme-platform', values: { ref: 'registry.acme.example/catalogs/platform:1.4.0', identity: 'x', issuer: 'y' } }] } as never);
    const g = document.createElement('div'); document.body.append(g);
    apps.push(mount(ShareCatalog, { target: g, props: { auto: true } }));
    await settle();
    const rows = [...document.querySelectorAll('[role=dialog] [data-share]')].map((r) => r.querySelector('.t1')!.textContent);
    expect(rows).toEqual(['acme-platform', 'Pacto starter catalog']);
    expect(document.querySelector('[role=dialog] [data-share="starter-catalog"]')!.textContent).toContain('ghcr.io/trianalab/pacto/starter-catalog:5.0.0');
  });
});

describe('Add a cluster (C14)', () => {
  const src = { providers: { meta: { sources: [] }, providers: [] }, sources: [], clusters: { hub: { uid: 'h', name: 'hub' }, clusters: [], candidates: [], repository: 'reg.example/pacto-targets' }, caps: null };
  it('names the typed cluster in its command at once, copies it and names it in the progress line', async () => {
    frame();
    const copy = vi.spyOn(navigator.clipboard ?? (Object.assign(navigator, { clipboard: { writeText: async () => {} } }).clipboard), 'writeText').mockResolvedValue();
    apps.push(mount(ViewAddCluster, { target: document.body, props: { src: src as never, install: { argocd: null, flux: null }, route: at('#/sources/add-cluster?cl=eu-west') } }));
    await settle();
    expect(document.querySelector('.join-st')!.textContent).toContain('eu-west');
    const nm = document.querySelector<HTMLInputElement>('[data-f="nm"]')!;
    nm.value = 'ap-dev'; nm.dispatchEvent(new Event('input', { bubbles: true })); await settle();
    expect(document.querySelector('[aria-label="Member install command"]')!.textContent).toContain('--kube-context ap-dev');
    document.querySelector<HTMLButtonElement>('[data-copy-install]')!.click();
    await settle();
    expect(copy).toHaveBeenCalledWith(expect.stringContaining('--kube-context ap-dev'));
  });
});

describe('the environment form (B10)', () => {
  it('asks for the lifetime, and for a temporary environment the service, expiry and owner, planned on that service', async () => {
    // the service and the owner team both name what the fleet holds (EntityPick)
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ label: 'payments', services: 1 }, { label: 'payments-leads', services: 1 }], total: 2 } as never);
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', declarations: '', intentDigest: 'sha256:p' } as never);
    const map = { rungs: [], ladders: [], gates: [], asOf: '', completeness: 'complete' };
    apps.push(mount(EnvCreate, { target: document.body, props: { map: map as never, draft: { envs: [], ladders: [] }, onedit: () => {} } }));
    await settle();
    expect([...document.querySelectorAll<HTMLInputElement>('[data-envc-life]')].map((i) => i.value)).toEqual(['persistent', 'temporary']);
    const name = document.querySelector<HTMLInputElement>('[data-envc-name]')!;
    name.value = 'pr-42'; name.dispatchEvent(new Event('input', { bubbles: true }));
    document.querySelector<HTMLInputElement>('[data-envc-life="temporary"]')!.click(); flushSync();
    const set = (sel: string, v: string) => { const i = document.querySelector<HTMLInputElement>(sel)!; i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); };
    set('[data-envc-svc]', 'payments'); set('[data-envc-exp]', '2099-01-02T03:04'); set('[data-envc-owner]', 'payments-leads'); flushSync(); await settle();
    expect(document.querySelector('[data-envc-cluster]'), 'a temporary environment is no platform map placement').toBeNull();
    // R17-25: the temporary flow's primary names what it adds, as the lasting one's does
    const review = [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) => /^Add pr-42/.test(b.textContent?.trim() ?? ''))!;
    review.click();
    await settle();
    expect(plan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'service', name: 'payments', edit: { add_environments: [expect.objectContaining({ name: 'pr-42', lifetime: 'temporary', expires: new Date('2099-01-02T03:04').toISOString().replace(/\.\d{3}Z$/, 'Z'), owner: { team: 'payments-leads' } })] } }));
  });

  // R12-31 (RC69) supersedes R9-08: a ladder's + and + New environment are two doors into one form with one option set;
  // the form states the persistent-step rule, and Temporary says why the path field is gone instead of hiding it
  it('R12-31: a ladder\'s + offers both lifetimes, states the rule and says why Temporary has no place on the path', async () => {
    const map = { rungs: [], ladders: [], gates: [], asOf: '', completeness: 'complete' };
    const draft = { envs: [{ id: 'test', name: 'test' }, { id: 'prod', name: 'prod' }], ladders: [{ id: 'main', name: 'main', path: ['test', 'prod'] }] };
    apps.push(mount(EnvCreate, { target: document.body, props: { map: map as never, draft: draft as never, onedit: () => {}, lid: 'main', at: 1 } }));
    await settle();
    expect(document.querySelectorAll('[data-envc-life]').length).toBe(2);
    expect(document.querySelector('[data-envc-limits]')!.textContent).toMatch(/A persistent environment is a step on the path/);
    document.querySelector<HTMLInputElement>('[data-envc-life="temporary"]')!.click(); flushSync();
    expect(document.querySelector('[data-envc-nowhere]')!.textContent).toMatch(/the place on main, between test and prod stays unused/);
  });

  it('W04: Review names the missing field, in a fixed order, as the form fills', async () => {
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ label: 'payments' }], total: 1 } as never);
    apps.push(mount(EnvCreate, { target: document.body, props: { map: { rungs: [] } as never, draft: { envs: [], ladders: [] }, onedit: () => {} } }));
    await settle();
    document.querySelector<HTMLInputElement>('[data-envc-life="temporary"]')!.click(); flushSync();
    const why = () => { const b = document.querySelector<HTMLButtonElement>('[data-cf-review]')!; return b.disabled ? document.getElementById(b.getAttribute('aria-describedby')!)!.textContent : ''; };
    const set = (sel: string, v: string) => { const i = document.querySelector<HTMLInputElement>(sel)!; i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };
    expect(why()).toBe('Give the environment a name.');
    set('[data-envc-name]', 'pr-43'); await settle();
    expect(why()).toBe('Give the service that declares it.');
    // the service is judged by the server's entity rule (POST /api/field-check) after CHECK_MS
    set('[data-envc-svc]', 'payments'); await checksIdle(); await settle();
    expect(why()).toBe('Give its expiry.');
  });

  // R7-23 (RC69), the property over every door: + New environment, a ladder's + and a step's + open the one form with the
  // same option set, the position included; an empty temporary form adds nothing to Review
  it.each([['+ New environment', {}], ["a ladder's +", { lid: 'main', at: 2 }], ["a step's +", { lid: 'main', at: 1 }]])('R7-23: %s opens the one form, the position a field of it', async (_door, at) => {
    const map = { rungs: [], ladders: [], gates: [], asOf: '', completeness: 'complete' };
    const draft = { envs: [{ id: 'test', name: 'test' }, { id: 'prod', name: 'prod' }], ladders: [{ id: 'main', name: 'main', path: ['test', 'prod'] }] };
    apps.push(mount(EnvCreate, { target: document.body, props: { map: map as never, draft: draft as never, onedit: () => {}, ...at } }));
    await settle();
    // R12-31: every door offers both lifetimes
    expect([...document.querySelectorAll<HTMLInputElement>('[data-envc-life]')].map((i) => i.value)).toEqual(['persistent', 'temporary']);
    const where = document.querySelector<HTMLSelectElement>('[data-envc-where]')!;
    expect([...where.options].map((o) => o.textContent)).toEqual(['Beside the ladders, no step yet', 'On main, before test', 'On main, between test and prod', 'On main, after prod']);
    expect(where.value).toBe('lid' in at ? `main|${(at as { at: number }).at}` : '');
    document.querySelector<HTMLInputElement>('[data-envc-life="temporary"]')!.click(); flushSync();
    expect(document.querySelector('[data-cf-review]')!.textContent, 'nothing added yet').not.toMatch(/\(1\)/);
  });

  it('is the same form to change a temporary environment, planning its new expiry', async () => {
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ label: 'payments' }], total: 1 } as never);
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', declarations: '', intentDigest: 'sha256:p' } as never);
    apps.push(mount(EnvCreate, { target: document.body, props: { edit: { service: 'payments', name: 'pr-42', expires: '2099-01-01T00:00:00Z', owner: 'payments' } } }));
    await settle();
    expect(document.querySelector<HTMLInputElement>('[data-envc-svc]')!.disabled).toBe(true);
    const exp = document.querySelector<HTMLInputElement>('[data-envc-exp]')!;
    exp.value = '2099-02-01T00:00'; exp.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await settle();
    [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) => /Review/.test(b.textContent ?? ''))!.click();
    await settle();
    expect(plan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'service', name: 'payments', edit: { set_environment_expires: [{ name: 'pr-42', expires: new Date('2099-02-01T00:00').toISOString().replace(/\.\d{3}Z$/, 'Z') }] } }));
  });
});
