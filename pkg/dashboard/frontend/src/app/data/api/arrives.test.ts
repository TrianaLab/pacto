import { CI_STEP_SAID } from '../../kit/vocab.ts';
import { session } from '../../../lib/session.svelte.ts';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const api = vi.hoisted(() => ({
  facts: vi.fn().mockRejectedValue(new Error('unread')),
  deliveryEnvironments: vi.fn(),
  fleetEntities: vi.fn(),
  audit: vi.fn(),
  fleetOverview: vi.fn(),
  fleetProviders: vi.fn(),
  capabilities: vi.fn(),
  blockPlan: vi.fn(),
  blockPublish: vi.fn(),
  fleetClusters: vi.fn(),
  fleetEntityDetail: vi.fn(),
  fleetAffected: vi.fn(),
  blockGet: vi.fn(),
  blockList: vi.fn(),
  deliveryAdoptions: vi.fn(),
  fleetDeclare: vi.fn(),
  // R15-forms: the field rules (POST /api/field-check) hold every value these tests type
  fieldCheck: vi.fn(async () => ({ refusals: [] })),
  fieldRules: vi.fn(),
}));
vi.mock('../../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../../lib/api.ts')>()), api }));

import { setValuesOf, setShow, setYaml, valueAt, diffOf, versionOf, fieldMap, restOf, SETI, SETG, type SetDecl } from './settings.ts';
import SCHEMA from '../../../../../../block/schema/settings.schema.json' with { type: 'json' };
const SETG_N = SETG.length;
import { ladderAt, edDeleteLadder } from './arrives.ts';
import { onSteps, cfGoalHref, ladderChange, STARTER, cfStarters, runsOf, edFrom, edDiff, edGraph, stepOf, goalOf, mapOf, mapYaml, mapDoc, availOf, rulesOf, gateBlocksOf, followsWords, selMatch, cfFound, cfPickKey, cfAcceptHref, cfChartPick, releasesOf, cfNew, cfIfaces, cfChange, cfYaml, cfTabs, cfStepOf, cfOwnPick, starterNote, edRenameEnv, edRunsOn, edPlacements, type EdDraft, edRetireEnv, edDeleteEnv, edAddEnv, reposOf, splitOfferings, repoPath, repoRows, planWord, callerWord, badgeLine, type PlatformMap, edDropGate, gateEdit, edLoad, edSave, edAsked, edPending, edAskedDraft, edRebase, cfSave } from './arrives.ts';
import { ApiError } from '../../../lib/api.ts';
import BLOCK_STARTS from '../../../lib/generated/block-starts.json' with { type: 'json' };
import { ui } from '../../ui.svelte.ts';
import Frame from '../../Frame.svelte';
import { resetCore } from '../core.ts';
import { fieldRules } from '../fieldRules.svelte.ts';
import AreaPage from '../../testdata/AreaPage.svelte';
import ViewSettings from '../../views/arrives/ViewSettings.svelte';
import EnvPanel from '../../views/delivery/EnvPanel.svelte';
import { pages } from '../../views/arrives/index.ts';
import { loadAt } from '../../testdata/pages.ts';
// what each page's load takes from the address
const derive = (r: Route) => ({ goal: goalOf(r.query), step: stepOf(r.query), use: r.query.get('use') || '', unknown: r.query.get('goal') || '', id: r.seg[1] ?? '', path: r.seg.slice(1).join('/') });
import { route as resolve, type Route } from '../../router.ts';
import * as drafts from '../draftStore.ts';

// a part of The platform (W5 P2) is its panel over the scene: BuildPath with the settings editor of that home as its part
const asPart = (home: string, p: Record<string, unknown>) => ({ map: null, part: { view: ViewSettings, props: { ...p, home } } });
const at = (hash: string) => { const r = resolve(hash); if (r.kind !== 'area') throw new Error(hash + ' is not ported'); return r.route as Route; };
// the served field rules' bounds (GET /api/field-rules)
const RULES = { namePattern: '^[a-z]+$', nameMax: 63, reasonMax: 500, exceptionDays: 30, rules: [], sourceFields: {} };
const meta = { asOf: '2026-11-30T10:00:00Z', completeness: 'complete' };
const ENV = {
  environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [],
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'dev', to: 'prod', gates: [{ type: 'approval', rule: '1 approval', state: 'pass', stages: 1, group: 'services' }] }] }],
};

describe('the arrives-with routes (M10)', () => {
  // the unsaved changes bar every Build page draws reads the joined clusters: unread by default, a test answers its own
  beforeEach(() => { resetCore(); for (const f of Object.values(api)) f.mockReset(); /* a reset list read answers an empty list, never undefined (no server answers that): a catalog read a test left on its way lands after the next reset (ci-dashboard: wholeList read .entities of undefined) */ api.fleetEntities.mockResolvedValue({ entities: [], count: 0, total: 0 }); api.fleetClusters.mockRejectedValue(new ApiError(503, 'unread', 'NoRegistry')); api.blockList.mockRejectedValue(new ApiError(503, 'unread', 'NoRegistry')); api.audit.mockRejectedValue(new ApiError(503, 'unread', 'NoRegistry')); api.fieldRules.mockResolvedValue(RULES); document.body.innerHTML = ''; });

  it('reads the platform map from the ladders of the environments read and the catalog', async () => {
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetEntities.mockResolvedValue({ entities: [{ label: 'postgres', key: 'offering:postgres' }], count: 1, total: 1, meta });
    const p = await loadAt(pages, at('#/build'));
    const m = p.map as NonNullable<PlatformMap>;
    expect(m.rungs.map((r) => r.id)).toEqual(['dev', 'prod']);
    expect(m.ladders[0]).toMatchObject({ id: 'web', path: ['dev', 'prod'] });
    expect(m.gates).toEqual([{ type: 'approval', label: expect.any(String), steps: 1, rule: '1 approval' }]);
    expect((p.cat as { offerings: { n: string }[] }).offerings.map((o) => o.n)).toContain('postgres');
    expect(mapDoc(m)).toEqual({ environments: [{ name: 'dev' }, { name: 'prod' }], ladders: [{ name: 'web', path: ['dev', 'prod'], gates: { 'dev>prod': ['approval'] } }] });
    expect(mapYaml(m)).toContain('    path:\n      - dev\n      - prod\n');
  });

  it('draws a ladder and an environment the published map declares and no Stage follows yet, so a publish keeps them', () => {
    const doc = { environments: [{ name: 'dev' }, { name: 'prod' }, { name: 'staging' }], ladders: [{ name: 'web', path: ['dev', 'prod'] }, { name: 'edge', path: ['staging', 'prod'], gates: { 'staging>prod': ['person'] } }] };
    const m = mapOf({ ...ENV, ...meta } as never, '', doc, { person: 'person' });
    expect(m.rungs.map((r) => r.id)).toEqual(['dev', 'prod', 'staging']);
    expect(m.ladders.map((l) => [l.name, l.path.join('>')])).toEqual([['web', 'dev>prod'], ['edge', 'staging>prod']]);
    expect(m.ladders[1].gates['staging>prod']).toMatchObject([{ type: 'person', block: 'person', platform: true, stages: 0 }]);
    expect((mapDoc(m).ladders as { name: string }[]).map((l) => l.name)).toEqual(['web', 'edge']);
  });

  it('plans an edited Code view as the text it shows, which the server reads and refuses (R15-fields)', async () => {
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetEntities.mockResolvedValue({ entities: [], count: 0, total: 0, meta });
    const m = (await loadAt(pages, at('#/build'))).map as NonNullable<PlatformMap>; const d = edFrom(m);
    // R15-fields: the edited text goes to the server as it is (valuesYaml), which reads it or refuses it at valuesYaml
    const edited = mapYaml(m, d).replace('- prod\n', '- staging\n');
    expect(ladderChange(m, d, edited)).toEqual({ kind: 'ladder', name: 'platform-map', valuesYaml: edited });
    expect(ladderChange(m, d, mapYaml(m, d))).toMatchObject({ kind: 'ladder', name: 'platform-map', values: { environments: [{ name: 'dev' }, { name: 'prod' }] } });
  });

  it('splits the offerings repository into each declared offering\'s own', async () => {
    const kinds = ['application/vnd.pacto.block.offering.v1'];
    api.audit.mockImplementation(async (q: { object?: string[] }) => (q.object ? { events: [], total: q.object[0] === 'bucket' ? 3 : 2 } : { events: [{ object: 'queue' }, { object: 'postgresql' }, { object: 'bucket' }], total: 9 }));
    const out = await splitOfferings([{ k: 'contract', t: 'Contracts', kinds: ['c'], count: 1, q: '' }, { k: 'offering', t: 'Offerings', kinds, count: 9, q: 'closed parameters, fixed or tunable' }], ['postgresql', 'redis']);
    // postgresql is the one the catalog declares; bucket and queue stay in the offerings' own repository
    expect(out.map((r) => [r.t, r.count, r.obj])).toEqual([['Contracts', 1, undefined], ['Offering postgresql', 2, 'postgresql'], ['Offerings, every one', 9, undefined]]);
  });

  it('reads what each environment offers from the newest published platform map, and keeps it in the next document', async () => {
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetEntities.mockResolvedValue({ entities: [], count: 0, total: 0, meta });
    api.blockList.mockResolvedValue({ blocks: [{ kind: 'ladder', name: 'platform-map', ref: 'r', values: { environments: [{ name: 'prod', offerings: ['postgres'] }], ladders: [] } }], hidden: 0, pinned: false });
    const m = (await loadAt(pages, at('#/build'))).map as NonNullable<PlatformMap>;
    expect(m.avail).toEqual({ prod: ['postgres'] }); // dev is not listed: unknown, never none
    // R8-07 (RC73): the next document is the published one; dev, read from the Stages only, is not written into it
    expect(mapDoc(m).environments).toEqual([{ name: 'prod', offerings: ['postgres'] }]);
    expect(availOf(null)).toBeUndefined();
    expect(rulesOf([{ name: 'platform-map', values: { assignments: [{ ladder: 'web', default: true }, { ladder: 'data', domain: 'data' }] } }])).toEqual({ web: { k: 'default' }, data: { k: 'domain', v: 'data' } });
    const r = { ...m, rules: { web: { k: 'default' as const } } };
    expect(edFrom(r).ladders[0].rule).toEqual({ k: 'default' }); // the published rule, read into the draft
    expect(edDiff(r, edFrom(r))).toEqual([]); // and not a change
  });

  it('leaves a read that fails unknown instead of failing the page', async () => {
    api.deliveryEnvironments.mockRejectedValue(new Error('403'));
    api.fleetEntities.mockResolvedValue({ entities: [], count: 0, total: 0, meta });
    expect(await loadAt(pages, at('#/build'))).toMatchObject({ map: null });
    resetCore();
    // nothing read at all (build-33: the engine did not load): the page fails with its Try again, never a blank map
    api.fleetEntities.mockRejectedValue(new Error('down'));
    await expect(loadAt(pages, at('#/build'))).rejects.toThrow('403');
  });

  it('checks the typed map through POST /api/block/plan and shows the refusal the kernel answers', async () => {
    (sessionStorage.clear(), localStorage.clear());
    api.blockPlan.mockRejectedValue(Object.assign(new ApiError(422, 'ladder blocks arrive with the declarative platform update', 'KindNotPlanned')));
    const m = mapOf({ ...ENV, ...meta } as never);
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/advanced'), map: m, cat: null } });
    flushSync();
    const ta = document.body.querySelector<HTMLTextAreaElement>('#cv-src')!;
    ta.value = ta.value + '\n'; ta.dispatchEvent(new Event('input', { bubbles: true }));
    // the code stays on data-code for tools and never reads as text (flow audit B6)
    await vi.waitFor(() => expect(document.body.querySelector('#cv-errs [data-code="KindNotPlanned"]')).not.toBeNull(), { timeout: 3000 });
    expect(document.body.querySelector('#cv-errs')?.textContent).not.toContain('KindNotPlanned');
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'ladder', name: 'platform-map' }));
    // the typed YAML is the shared draft's own text: the unsaved changes bar plans it
    expect(drafts.read<string>('platform-map-code', 'platform')?.value).toBe(ta.value);
    unmount(app);
  });

  it('leaves publishing the map to the one Review and publish (#600 M15l)', () => {
    (sessionStorage.clear(), localStorage.clear());
    const m0 = mapOf({ ...ENV, ...meta } as never);
    drafts.save('platform-map', 'platform', { ...edFrom(m0), maxLifetime: '7d' }, { base: { rev: '' }, source: '' });
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path'), map: m0, cat: null } });
    flushSync();
    expect(document.body.querySelector('[data-cvpublish]')).toBeNull();
    expect(document.body.textContent).not.toContain('Publish the map');
    // the sticky bar names the unsaved changes and opens their Review and publish (#600 M16 phase 9)
    expect(document.body.querySelector('[data-bk-bar]')?.textContent).toContain('Unsaved changes');
    expect(document.body.querySelector('[data-bk-bar] [data-cf-review]')?.textContent).toBe('Review and publish');
    (sessionStorage.clear(), localStorage.clear());
    unmount(app);
  });

  it('reorders and takes off a ladder step on Path to production as a draft, and inserts with \'+\' through the create mode', () => {
    (sessionStorage.clear(), localStorage.clear());
    const m = mapOf({ ...ENV, environmentNames: ['dev', 'staging', 'prod'], ladders: [{ ...ENV.ladders[0], stations: ['dev', 'prod'] }, { ...ENV.ladders[0], id: 'data', name: 'data', services: 0, segments: [], stations: ['dev', 'staging'] }], ...meta } as never);
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path?focus=ladder:web'), map: m, cat: null } });
    flushSync();
    // the ladder panel (#600 M15i): one horizontal strip, its title the steps in order
    const steps = () => [...document.body.querySelectorAll('.ladp .mt-steps > li.ed-chip > .t1')].map((x) => x.textContent);
    expect(steps()).toEqual(['dev', 'prod']);
    expect(document.body.querySelector('.ladp #mtc-h')?.textContent).toContain('dev → prod');
    expect([...document.body.querySelectorAll('.ladp [data-ld-ins]')].map((x) => x.getAttribute('data-ld-ins'))).toEqual(['web|0', 'web|1', 'web|2']);
    (document.body.querySelector('[aria-label="Move dev later"]') as HTMLButtonElement).click(); flushSync();
    expect(steps()).toEqual(['prod', 'dev']);
    document.body.querySelector<HTMLElement>('[data-ld-step-i="web|1"]')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', altKey: true, bubbles: true })); flushSync();
    expect(steps()).toEqual(['dev', 'prod']);
    unmount(app); document.body.innerHTML = '';
    // '+' at the end opens the create mode: staging is taken, so Use it here puts it on the ladder
    const ins = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path?focus=' + encodeURIComponent('ins:web:2')), map: m, cat: null } });
    flushSync();
    const name = document.body.querySelector<HTMLInputElement>('[data-envc-name]')!;
    name.value = 'staging'; name.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    // the name is taken by the very environment it offers: a friendly offer, never an error code or a red field
    expect(document.body.querySelector('#envc-nh')?.textContent).toContain('staging already exists');
    expect(document.body.querySelector('#envc-nh')?.textContent).not.toContain('NameTaken');
    expect(name.hasAttribute('aria-invalid')).toBe(false);
    const add = document.body.querySelector<HTMLButtonElement>('[data-envc-add]')!;
    // Add to draft waits on the plan check of the name typed: busy (kit/Act), never a disabled control with a reason to fix
    expect(add.getAttribute('aria-busy')).toBe('true');
    document.body.querySelector<HTMLButtonElement>('[data-envc-use="staging"]')!.click(); flushSync();
    // R8-24 (RC69): Use it here stays on the form, so the move-checks choice is made before staging joins the ladder
    // (at the end of a ladder there are no checks to move, so it joins at once)
    if (document.body.querySelector('[data-envc-useadd]')) {
      expect(document.body.querySelector('[data-envc-mv]')).not.toBeNull();
      document.body.querySelector<HTMLButtonElement>('[data-envc-useadd="staging"]')!.click(); flushSync();
    }
    expect(drafts.read<EdDraft>('platform-map', 'platform')!.value.ladders[0].path).toEqual(['dev', 'prod', 'staging']);
    unmount(ins); (sessionStorage.clear(), localStorage.clear());
  });

  it('reads the registries, the installation, what Pacto found and who an advisory affects', async () => {
    api.audit.mockResolvedValue({ registries: [{ registry: 'ghcr.io/o', state: 'unknown', events: 0 }], facets: { kinds: [{ value: 'contract', count: 3 }] }, total: 3, hidden: 1, ...meta });
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, environments: [{ environment: 'prod', pointer: 'sha256:aa' }], ...meta });
    const reg = await loadAt(pages, at('#/build/registry'));
    expect(reg.registry).toMatchObject({ hidden: 1, kinds: [{ value: 'contract', count: 3 }] });
    expect(reg.runs).toEqual({ by: { 'sha256:aa': ['prod'] }, partial: false });
    expect(reg.cur).toMatchObject({ k: 'contract', t: 'Contracts' });
    expect(api.audit).toHaveBeenLastCalledWith({ kind: ['contract'], limit: 6 });
    api.fleetAffected.mockResolvedValue({ query: 'CVE-1', items: [], summary: {} });
    resetCore(); // the environments read is shared by every page within a snapshot: new ladders are a new snapshot
    api.deliveryEnvironments.mockResolvedValue({ ladders: [{ segments: [{ from: 'test', to: 'prod', gates: [{ type: 'vuln', rule: 'No open vulnerability at or above critical in a signed scan no older than 168h', threshold: { severity: 'critical', maxScanAge: '168h' }, state: 'clear', stages: 1, group: 'services' }] }] }] });
    expect(await loadAt(pages, at('#/vulnerabilities/CVE-1'))).toMatchObject({ adv: { query: 'CVE-1', items: [], summary: {} }, gates: [{ into: 'prod', th: { severity: 'critical', maxScanAge: '168h' }, rule: 'No open vulnerability at or above critical in a signed scan no older than 168h' }] });
    expect(api.fleetAffected).toHaveBeenCalledWith('CVE-1', 500, ['affected', 'underInvestigation', 'notAffected']);
    expect(api.fleetAffected).toHaveBeenCalledWith('CVE-1', 50, ['unknown']);
  });

  it('reads a repository by the key the address writes out, and says null for one Pacto does not know', async () => {
    const d = { entity: { kind: 'repository', key: 'github.com/o/r', label: 'github.com/o/r' }, repository: { facts: {}, services: [], owners: [], publishes: [], runs: [] }, meta };
    api.fleetEntities.mockResolvedValue({ entities: [{ kind: 'repository', key: 'github.com/o/r', label: 'github.com/o/r' }], meta });
    api.fleetEntityDetail.mockResolvedValue(d);
    expect(await loadAt(pages, at('#/repositories/github.com/o/r'))).toEqual({ path: 'github.com/o/r', repo: d });
    expect(api.fleetEntityDetail).toHaveBeenCalledWith('repository', 'github.com/o/r');
    expect(await loadAt(pages, at('#/repositories/github.com/o/nope'))).toEqual({ path: 'github.com/o/nope', repo: null });
  });

  it('lists a repository\'s CI runs and publishes newest first, and never reads an unread plan as checked', () => {
    const rows = repoRows({ runs: [{ kind: 'publish', service: 'pay', ref: 'main', state: 'unknown', at: '2026-11-01T00:00:00Z' }], publishes: [{ service: 'pay', version: '1.2.0', signature: 'verified', revision: { label: 'pay@1.2.0' }, at: '2026-11-02T00:00:00Z' }] } as never);
    expect(rows.map((r) => [r.kind, r.href, r.tone, r.word])).toEqual([['published', '#/services/pay/v/1.2.0', 'ok', 'signature verified'], ['publish', '#/metrics/runs?svc=pay', 'unknown', 'unknown']]);
    expect([planWord('clear'), planWord(undefined), callerWord('nope')]).toEqual(['checked', 'unknown', 'CI unknown']);
    expect(badgeLine('https://p.io/', 'pay[x]', 'github.com/o/r')).toBe('[![Pacto plan for pay\\[x\\]](https://p.io/badge/pay%5Bx%5D/ci-plan.svg)](https://p.io/#/repositories/github.com/o/r)');
    expect(badgeLine('https://p.io/', 'pay', 'github.com/o/r', true)).toBe('[![Pacto plan](https://p.io/badge/pay/ci-plan.svg)](https://p.io/#/repositories/github.com/o/r)');
  });

  it('says unknown for a setting the host has not read and the chart default only beside a declaration', () => {
    const f = (x: object) => ({ provenance: 'host', source: 'chart', completeness: 'unknown', asOf: null, ...x });
    const host = setValuesOf({ profile: f({ value: null }), registry: f({ value: 'ghcr.io/o' }), delivery: f({ enabled: null, appliers: [{ manager: 'flux', mode: 'adopted' }] }), provisioning: f({ engine: 'unknown' }), mcp: f({ served: true }), clusters: f({}) } as never);
    expect(Object.fromEntries(Object.entries(host).map(([k, x]) => [k, x.v]))).toEqual({ registry: 'ghcr.io/o', 'dashboard.mcp.enabled': true, 'delivery.flux.enabled': true });
    const fm = fieldMap(SCHEMA);
    const rc = fm.get('replicaCount')!;
    expect(setShow({}, valueAt('replicaCount', rc, undefined, host))).toBe('not read: the installation does not report it');
    const decl = { kind: 'settings', name: 'pacto-settings', ref: 'r/pacto-settings:settings-2@sha256:b', signer: 'alice', values: { profile: 'platform', delivery: { breakGlass: { windowMinutes: 60 } } } };
    expect(versionOf(decl)).toBe('2');
    expect(valueAt('profile', fm.get('profile'), decl, host)).toMatchObject({ v: 'platform', src: 'declared' });
    expect(valueAt('scope', fm.get('scope'), decl, host)).toMatchObject({ src: 'chart default' });
    expect(setShow({ unit: 'min' }, valueAt('delivery.breakGlass.windowMinutes', undefined, decl, host))).toBe('60 min');
    expect(setShow({ labels: { cluster: 'Whole cluster' } }, { v: 'cluster', src: '', tip: '' })).toBe('Whole cluster');
    expect(diffOf({ a: { b: 1 }, c: 2 }, { a: { b: 2 }, c: 2, d: true })).toEqual([['a.b', 1, 2], ['d', undefined, true]]);
    expect(setYaml({ registry: 'ghcr.io/o', dashboard: { mcp: { enabled: true } }, x: 'a b' })).toBe('registry: ghcr.io/o\ndashboard:\n  mcp:\n    enabled: true\nx: "a b"');
    // every curated row is a key of the chart's values.schema.json, and the rest sit under Every chart value
    expect(SETI.filter((it) => !fm.has(it.key)).map((it) => it.key)).toEqual([]);
    expect(restOf(SCHEMA).flatMap((g) => g.fields).some((x) => SETI.some((it) => it.key === x.key))).toBe(false);
  });

  const HIST = [
    { kind: 'settings', name: 'pacto-settings', ref: 'reg/pacto-settings:settings-2@sha256:bbbb', signer: 'oidc:alice', values: { profile: 'platform', scope: 'cluster', replicaCount: 2 } },
    { kind: 'settings', name: 'pacto-settings', ref: 'reg/pacto-settings:settings-1@sha256:aaaa', signer: 'helm install', values: { profile: 'platform', scope: 'cluster', replicaCount: 1 } },
  ];
  const declOf = (write: boolean): SetDecl => ({ schema: SCHEMA, history: HIST, write, agents: [] });

  // W5 P2 (#706 D13), the class test by render: Settings and each platform part draw only the groups of their own home
  // (SETG[].home), whatever Find holds; a group of another home is a link to its home, never a row drawn here
  it.each([
    ['#/settings/people', 'settings'], ['#/settings/registry', 'settings'], ['#/settings/emergency', 'settings'], ['#/settings/chart', 'settings'],
    ['#/build/path/agents', 'platform/agents'], ['#/build/path/safety', 'platform/safety'],
  ])('%s renders only the settings groups of home %s, with and without Find', (hash, home) => {
    for (const q of ['', 'e', 'enabled']) {
      const props = home === 'settings' ? { inst: null, audit: null, clusters: ['hub'], decl: declOf(true) } : asPart(home, { inst: null, audit: null, clusters: ['hub'], decl: declOf(true) });
      const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at(q ? `${hash}?q=${q}` : hash), ...props } }); flushSync();
      const drawn = [...document.body.querySelectorAll('.set-g[data-sg]')].map((d) => d.getAttribute('data-sg')!).filter((k) => k !== 'all' && k !== 'history');
      expect(drawn.length, `${hash}?q=${q} draws a group`).toBeGreaterThan(0);
      expect(drawn.filter((k) => SETG.find((g) => g.k === k)?.home !== home), `${hash}?q=${q}`).toEqual([]);
      unmount(app); document.body.innerHTML = '';
    }
  });

  // at scale (W5 P2): a thousand agent access grants with 200-character names page, and a search narrows them
  it('pages a thousand agent access grants with long names and narrows them by a search', () => {
    const long = (i: number) => `grant-${String(i).padStart(4, '0')}-` + 'x'.repeat(189);
    const agents = Array.from({ length: 1000 }, (_, i) => ({ kind: 'agent-access', name: long(i), ref: `reg/pacto-agent-access:${long(i)}@sha256:${i}`, signer: 'oidc:alice', values: { identities: [`sa:agents:a${i}`], tools: ['pacto_block_list'], namespaces: ['*'] } }));
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path/agents'), ...asPart('platform/agents', { inst: null, audit: null, clusters: null, decl: { ...declOf(true), agents } }) } }); flushSync();
    expect(document.body.querySelectorAll('#set-agents .src-i').length).toBe(25);
    expect(document.body.querySelector('#set-agents .pager'), 'a pager under the list').not.toBeNull();
    const qi = document.body.querySelector<HTMLInputElement>('[data-agq]')!; qi.value = 'a999'; qi.dispatchEvent(new Event('input')); flushSync();
    expect([...document.body.querySelectorAll('#set-agents .src-i b')].map((x) => x.textContent)).toEqual([long(999)]);
    unmount(app); document.body.innerHTML = '';
  });

  it('opens Edit on an agent access row prefilled from the published document, which plans the same document again (M13c2)', async () => {
    (sessionStorage.clear(), localStorage.clear());
    const agents = [{ kind: 'agent-access', name: 'reviewers', ref: 'reg/pacto-agent-access:reviewers-1@sha256:cc', signer: 'oidc:alice', values: { identities: ['sa:agents:reviewer'], tools: ['pacto_block_list', 'pacto_block_plan'], namespaces: ['*'], environments: ['dev'] } }];
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path/agents'), ...asPart('platform/agents', { inst: null, audit: null, clusters: null, decl: { ...declOf(true), agents } }) } }); flushSync();
    document.body.querySelector<HTMLButtonElement>('[data-agedit="reviewers"]')!.click();
    // RC46 (R11-07): opening the edit keeps no draft; the address names what is edited and where it returns (#600 M15l P8)
    expect(drafts.read('wizard', 'agent')).toBeNull();
    expect(location.hash).toBe('#/build/new?goal=agent&step=1&edit=reviewers&back=%23%2Fbuild%2Fpath%2Fagents');
    // the row is a sentence derived from its tools and where it acts (#600 M16 phase 11)
    const row = document.body.querySelector('#set-agents .src-i')!;
    expect(row.querySelector('b')!.textContent).toBe('reviewers');
    expect(row.querySelector('[data-aglevel]')!.textContent).toBe('can draft changes in dev; a person approves each one');
    expect(row.textContent).toContain('sa:agents:reviewer · signed by alice');
    unmount(app);
    document.body.innerHTML = '';
    api.blockPlan.mockResolvedValue({ kind: 'agent-access', name: 'reviewers', declarations: 'identities: []', intentDigest: 'sha256:a', changed: ['tools'], refusals: [] });
    // the form opens on the grant as published, read by the edit its address names
    api.blockList.mockResolvedValue({ blocks: agents });
    location.hash = '#/build/new?goal=agent&step=4&edit=reviewers';
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=agent&step=4&edit=reviewers'), map: null, clusters: null } });
    await vi.waitFor(() => expect(document.body.querySelector('[data-cfchanged]')?.textContent).toBe('Changes tools'));
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'agent-access', name: 'reviewers', values: expect.objectContaining({ identities: ['sa:agents:reviewer'], environments: ['dev'] }) }));
    expect(document.body.textContent).toContain('Editing agent access reviewers');
    // a prefilled form is not a draft: nothing is kept until the person changes something
    expect(drafts.read('wizard', 'agent')).toBeNull();
    unmount(four);
    // the form asks only what the document carries: no expiry and no role it would never write (P7)
    const two = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=agent&step=2&edit=reviewers'), map: null, clusters: null } });
    flushSync();
    expect(document.body.querySelector('[data-cff="expDays"]')).toBeNull();
    expect(document.body.textContent).not.toMatch(/expires in|Role, read-only/);
    unmount(two);
  });

  // R6-34 (RC58): with a grant of a level published, its button adds the agent to that grant (Who may connect), never a
  // second grant of the same level through the whole wizard; a level with none starts the wizard at that level
  it('R6-34: Give an agent read-only access adds to the read-only grant that exists', () => {
    (sessionStorage.clear(), localStorage.clear());
    const agents = [{ kind: 'agent-access', name: 'agents-read-only', ref: 'reg/x:1@sha256:cc', signer: 'oidc:alice', values: { identities: ['sa:agents:a'], tools: ['pacto_block_list'], namespaces: ['*'] } }];
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path/agents'), ...asPart('platform/agents', { inst: null, audit: null, clusters: null, decl: { ...declOf(true), agents } }) } }); flushSync();
    const ro = document.body.querySelector<HTMLButtonElement>('[data-add-agent="read"]')!;
    expect(ro.getAttribute('data-add-to')).toBe('agents-read-only');
    expect(document.body.querySelector('a[data-add-agent="propose"]'), 'no propose grant yet: the wizard at that level').not.toBeNull();
    ro.click();
    expect(location.hash).toBe('#/build/new?goal=agent&step=3&edit=agents-read-only&back=%23%2Fbuild%2Fpath%2Fagents');
    unmount(app);
  });

  it('removing the last agent identity holds Continue with its reason and shows no error at the field (path-graph: Remove walk-x)', () => {
    drafts.save('wizard', 'agent', { name: 'reviewers', mode: 'read', ids: '', envs: [] }, { base: { rev: '' }, source: '' });
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=agent&step=3'), map: null, clusters: null } }); flushSync();
    const typed = document.body.querySelector<HTMLInputElement>('[data-cf-ids] input[data-cff="ids"]')!;
    typed.value = 'sa:agents:a'; typed.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    document.body.querySelector<HTMLButtonElement>('[data-cf-id-add]')!.click(); flushSync();
    document.body.querySelector<HTMLButtonElement>('[data-cf-id-rm]')!.click(); flushSync();
    const go = document.body.querySelector<HTMLButtonElement>('[data-cfnext="3"]')!;
    expect(go.disabled).toBe(true);
    expect(document.getElementById(go.getAttribute('aria-describedby')!)!.textContent).toBe('Give at least one agent identity.');
    expect(document.getElementById('cf-e-ids')?.hidden ?? true).toBe(true);
    unmount(app); document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear());
  });

  it('keeps the agent flow\'s Continue disabled with its reason until the step passes (path coverage, root cause 2)', () => {
    drafts.save('wizard', 'agent', { name: 'reviewers', mode: 'read', ids: '', envs: [] }, { base: { rev: '' }, source: '' });
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=agent&step=3'), map: null, clusters: null } }); flushSync();
    const go = document.body.querySelector<HTMLButtonElement>('[data-cfnext="3"]')!;
    expect(go.disabled).toBe(true);
    expect(document.getElementById(go.getAttribute('aria-describedby')!)!.textContent).toBe('Give at least one agent identity.');
    expect(document.body.textContent).not.toContain('ParameterRequired');
    unmount(app); document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear());
  });

  it('keeps the offer flow\'s Continue disabled with its reason until something is picked (path coverage, root cause 2)', () => {
    (sessionStorage.clear(), localStorage.clear());
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1'), cat: CAT, releases: [], teams: [] } }); flushSync();
    const go = document.body.querySelector<HTMLButtonElement>('[data-cfnext="1"]')!;
    expect(go.disabled).toBe(true);
    expect(document.getElementById(go.getAttribute('aria-describedby')!)!.textContent).toBe('Give what to offer: pick it.');
    unmount(app); document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear());
  });

  // flow audit C1 and C2: a view-only person reads one sentence and gets no control that changes agent access; the agent
  // access flow reads as a page of Settings > Agents, the one agent-access path
  it('shows a view-only person no Add agent, Edit or Revoke, and keeps the agent flow under The platform', async () => {
    const agents = [{ kind: 'agent-access', name: 'reviewers', ref: 'reg/pacto-agent-access:reviewers-1@sha256:cc', signer: 'oidc:alice', values: { identities: ['sa:agents:reviewer'], tools: ['pacto_block_list'], namespaces: ['*'], environments: ['dev'] } }];
    for (const [decl, who] of [[declOf(false), null], [declOf(true), { self: { agent: false, teams: ['orders'] }, mode: 'shared', signedIn: true, user: 'pat', name: 'Pat', groups: ['team-orders'] }]] as const) {
      session.data = who as never;
      const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path/agents'), ...asPart('platform/agents', { inst: null, audit: null, clusters: null, decl: { ...decl, agents } }) } }); flushSync();
      // W34 RC58: a person outside team platform drafts the grant (the form says so); with no write, the access request
      if (who) expect(document.body.querySelector('[data-add-agent-draft]')!.textContent).toContain('goes to them as a draft');
      else expect(document.body.querySelector('[data-add-agent]'), 'no Add agent').toBeNull();
      // R9-38 (RC81): a person whose change goes to team platform as a draft changes and revokes a grant too (the same
      // draft flow as Add); a view-only person gets none
      if (who) expect(document.body.querySelector('[data-agedit]'), 'Edit drafts the change').not.toBeNull();
      else expect(document.body.querySelector('[data-agedit], [data-agpropose]'), 'no Edit').toBeNull();
      // one permission sentence: view only, or for a person outside team platform that their changes go to it (cold test 12 C19)
      expect(document.body.textContent!.match(/view only|Only they change it/gi) ?? [], 'one permission sentence').toHaveLength(1);
      unmount(app); document.body.innerHTML = '';
    }
    session.data = null;
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path/agents'), ...asPart('platform/agents', { inst: null, audit: null, clusters: null, decl: { ...declOf(true), agents } }) } }); flushSync();
    // R6-34: reviewers is a read-only grant, so read-only access adds to it; no propose grant, so that one starts the wizard
    expect(document.body.querySelector('[data-add-agent="read"]')!.getAttribute('data-add-to')).toBe('reviewers');
    expect(document.body.querySelector('[data-add-agent="propose"]')!.getAttribute('href')).toContain('mode=propose');
    unmount(app); document.body.innerHTML = '';
    const flow = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=agent&step=1'), map: null, clusters: null } }); flushSync();
    expect([...document.body.querySelectorAll('.crumb a, nav[aria-label="Breadcrumb"] a')].map((a) => a.textContent)).toEqual(['Build', 'The platform', 'Agent access']);
    unmount(flow);
  });

  it('draws Settings from the newest settings declaration: its version, its values, its history, read-only without settingsWrite', async () => {
    location.hash = '#/settings';
    const tab = (t: string, extra = {}) => mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings/' + t), inst: null, audit: null, clusters: ['hub'], decl: declOf(false), ...extra } });
    // a part of The platform (W5 P2, D13): the same editor over the groups of its home
    const part = (t: string) => mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path/' + t), ...asPart('platform/' + t, { inst: null, audit: null, clusters: ['hub'], decl: declOf(false) }) } });
    const b = document.body;
    // the tabs (W5 P2, D13): one page, four tabs, each holding its own groups; the version is one chip in the header
    let app = tab('people'); flushSync();
    expect([...b.querySelectorAll('nav.tabs a')].map((a) => a.textContent)).toEqual(['People', 'Registry and signing', 'Emergency access', 'Chart values']);
    expect(b.querySelector('.ph .n')!.textContent).toBe("The installation's own facts.");
    expect(b.querySelector('.selfm summary')!.getAttribute('title')).toContain('Version 2');
    expect([...b.querySelectorAll('.set-g[data-sg]')].map((d) => d.getAttribute('data-sg'))).toEqual(['identity', 'owners']);
    expect(b.querySelector('#set-qn')!.textContent).toBe('Settings by group, more under Chart values > Every chart value');
    // Find searches every tab
    const qi = b.querySelector<HTMLInputElement>('#set-q')!; qi.value = 'leader election'; qi.dispatchEvent(new Event('input')); flushSync();
    expect(b.querySelector('#set-qn')!.textContent).toBe('Settings that match on every tab are listed below');
    expect(b.querySelector<HTMLElement>('[data-skey="leaderElection.enabled"]')!.hidden).toBe(false);
    qi.value = 'kernelEvidence.staleness'; qi.dispatchEvent(new Event('input')); flushSync();
    expect(b.querySelector('[data-skey="controller.kernelEvidence.staleness"]'), 'Every chart value answers the search').not.toBeNull();
    unmount(app);
    app = tab('chart'); flushSync();
    expect([...b.querySelectorAll('.set-g[data-sg]:not([data-sg="all"])')].map((d) => d.getAttribute('data-sg'))).toEqual(['profile', 'delivery', 'advanced']);
    expect(b.querySelector('[data-skey="replicaCount"] .set-ro')!.textContent).toBe('2');
    expect(b.querySelector('[data-skey="replicaCount"] .set-meta')!.textContent).toContain('declared');
    expect(b.querySelector('details[data-sg="profile"] select')).toBeNull();
    expect(b.querySelector('.callout.warn')!.textContent).toContain('local dashboard');
    const hist = b.querySelector('details[data-sg="history"]')!;
    expect(hist.querySelector('summary')!.textContent).toContain('version 2 is current');
    expect(hist.textContent).toContain('replicaCount: 1 → 2');
    expect(hist.querySelector('button:not(.cpb)'), 'no write control: only the revision reference\'s copy').toBeNull();
    expect(b.querySelector('#set-seed a')!.getAttribute('href')).toBe('#/build/path');
    (b.querySelector('input[value="oci"]') as HTMLInputElement).click(); flushSync();
    (b.querySelector('[data-xp-go]') as HTMLButtonElement).click(); flushSync();
    expect(b.querySelector('#xp-repo-e')!.getAttribute('data-code')).toBe('ParameterRequired');
    expect(b.querySelector('#xp-repo-e')!.textContent).not.toContain('ParameterRequired');
    expect(b.querySelector('.selfm')!.textContent).toContain('version 2 is current');
    expect(b.querySelector('.selfm .xu-d > summary')?.textContent).toBe('Expose the dashboard');
    unmount(app);
    app = part('agents'); flushSync();
    expect(b.querySelector('[data-skey="dashboard.mcp.enabled"] .set-meta')!.textContent).toContain('chart default');
    expect(b.querySelector('#set-agents')!.textContent).toContain('No agent access is published');
    unmount(app);
    // Safety rules: the emergency access rule only; its requests and open grants live on a Stage (More > Emergency access)
    // the accepted risks listed are the served security.exceptions rows (RC12), each carrying its signer and expiry
    const { serveFacts: serveRisks, settle: settleRisks } = await import('../facts.testkit.ts');
    serveRisks({ 'security.exceptions': { total: 1, known: true, rows: ['service=payments-service&id=CVE-1&version=2.2.0&signer=alice%40acme.io&expires=2026-12-30T00%3A00%3A00Z&reason=no+fix+yet'], unit: 'exception' } });
    app = part('safety'); flushSync();
    await settleRisks();
    expect(b.querySelector('[data-skey="delivery.breakGlass.enabled"]'), 'the emergency-access switch stays in Settings').toBeNull();
    expect(b.querySelector('#set-risks li')!.textContent).toContain('accepted by alice@acme.io, ends ');
    unmount(app);
    app = tab('emergency'); flushSync();
    expect(b.querySelector('[data-skey="delivery.breakGlass.enabled"]')).not.toBeNull();
    expect(b.querySelector('#breakglass')!.textContent).toContain('requested on a Stage');
    unmount(app);
    app = tab('registry'); flushSync();
    // the read switches sit with the data sources (D13); no Backstage URL or token row (P2)
    expect(b.querySelector('details[data-sg="integrations"]')).toBeNull();
    expect(b.querySelector('[data-skey="dashboard.backstage.url"]')).toBeNull();
    unmount(app);
    // an old ?open= address opens the tab that holds it
    app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings?open=breakglass'), inst: null, audit: null, clusters: null, decl: declOf(false) } }); flushSync();
    expect(b.querySelector('nav.tabs a[aria-current="page"]')!.textContent).toBe('Emergency access');
    unmount(app);
    // Advanced has no Form | Code switch of its own: the header's Code is the one Code entry, and it shows the settings YAML
    const code = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings/chart'), inst: null, audit: null, clusters: null, decl: declOf(false) } }); flushSync();
    expect(b.querySelector('[data-fc], .fc-code')).toBeNull();
    b.querySelector<HTMLButtonElement>('.ph .code-btn')!.click();
    expect(ui.dialog).toMatchObject({ kind: 'code' });
    expect((ui.dialog as { code: { files: { name: string; text: string }[] } }).code.files[0]).toMatchObject({ name: 'settings.yaml', text: expect.stringContaining('replicaCount: 2') });
    ui.dialog = null; unmount(code);
    const none = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings/chart'), inst: null, audit: null, clusters: null, decl: { schema: SCHEMA, history: [], write: false, agents: null } } }); flushSync();
    expect(b.querySelector('.selfm summary')!.getAttribute('title')).toContain('Settings not published yet');
    expect(b.querySelector('[data-skey="replicaCount"] .set-ro')!.textContent).toBe('not read: the installation does not report it');
    unmount(none); document.body.innerHTML = '';
  });

  it('edits a setting, previews the plan and publishes it as the next version when the caller may write settings', async () => {
    location.hash = '#/settings';
    api.blockPlan.mockResolvedValue({ kind: 'settings', changed: ['replicaCount'], intentDigest: 'sha256:i', declarations: 'replicaCount: 3\n' });
    // the store serves the published version once it is written (R4-01: the receipt waits for the read-back)
    api.blockPublish.mockImplementation(async () => { api.blockList.mockResolvedValue({ blocks: [{ ...HIST[0], ref: 'reg/pacto-settings:settings-3@sha256:c' }, ...HIST], hidden: 0, pinned: false }); return { ref: 'reg/pacto-settings:settings-3@sha256:c', draft: false }; });
    api.blockGet.mockResolvedValue({ inputSchema: SCHEMA });
    api.blockList.mockResolvedValue({ blocks: HIST, hidden: 0, pinned: false });
    api.capabilities.mockResolvedValue({ settingsWrite: true });
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings/chart'), inst: null, audit: null, clusters: null, decl: declOf(true) } }); flushSync();
    const b = document.body;
    expect(b.querySelector('details[data-sg="profile"] select')).not.toBeNull();
    const n = b.querySelector<HTMLInputElement>('[data-skey="replicaCount"] input[type=number]')!;
    n.value = '3'; n.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    expect(b.querySelector('#set-pend')!.textContent).toContain('Operator replicas: 2 → 3');
    // R5-04 (RC50): the one Review and publish (ChangeFlow), then the result named from the planned change
    (b.querySelector('#set-pend [data-cf-review]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(b.querySelector('#set-pend [data-cf-publish]')?.getAttribute('aria-busy')).toBeNull());
    expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'settings', values: { profile: 'platform', scope: 'cluster', replicaCount: 3 } });
    expect(b.querySelector('#set-pend .cf-sents')!.textContent).toContain('Operator replicas: 2 → 3');
    (b.querySelector('#set-pend [data-cf-publish]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(b.querySelector('#set-pend [data-cf-result]')?.getAttribute('data-cf-result')).toBe('Published'));
    expect(api.blockPublish).toHaveBeenCalledWith({ kind: 'settings', values: { profile: 'platform', scope: 'cluster', replicaCount: 3 }, intentDigest: 'sha256:i' });
    // Roll back to an earlier version: its whole document is the change; it opens the settings-rollback confirm, which
    // plans that version (installSettingsActs)
    expect([...b.querySelectorAll<HTMLButtonElement>('details[data-sg="history"] button')].find((x) => x.textContent === 'Roll back to version 1')!.dataset.act).toBe('settings-rollback:1');
    unmount(app); document.body.innerHTML = '';
  });

  it('keeps the create step between 1 and 4 and knows the goals', () => {
    expect(stepOf(new URLSearchParams('step=9'))).toBe(4);
    expect(stepOf(new URLSearchParams('step=x'))).toBe(1);
    expect(goalOf(new URLSearchParams('goal=offer'))?.[1]).toBe('Offer to teams');
    expect(goalOf(new URLSearchParams('goal=nope'))).toBeUndefined();
  });

  it('draws each route with the arrives-with block naming its story, and API strings as text', async () => {
    const draw = (hash: string, data: object = {}) => { const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at(hash), ...data } }); flushSync(); const h = document.body.innerHTML; unmount(app); document.body.innerHTML = ''; return h; };
    // the gated environments listed are the served settings.gated rows (RC12): unknown says so, known lists them
    const { serveFacts: serveGated, settle: settleGated } = await import('../facts.testkit.ts');
    const drawn = async (hash: string, data: object = {}) => { const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at(hash), ...data } }); flushSync(); await settleGated(); const h = document.body.innerHTML; unmount(app); document.body.innerHTML = ''; return h; };
    serveGated({});
    expect(await drawn('#/build/path/safety', asPart('platform/safety', {}))).toContain('Pacto cannot tell the environments a vulnerability gate guards');
    serveGated({ 'settings.gated': { total: 1, known: true, rows: ['prod'], unit: 'environment' } });
    expect(await drawn('#/build/path/safety', asPart('platform/safety', { gates: [{ into: 'prod', th: { severity: 'critical', maxScanAge: '168h' }, rule: 'r' }] }))).toContain('Into prod');
    expect(draw('#/vulnerabilities/CVE-1', { adv: { query: 'CVE-1', asOf: '', completeness: 'complete', items: [], total: 0, summary: { affected: 0, notAffected: 0, underInvestigation: 0, unknown: 2, notFound: 3 } } })).toContain('No signed SBOM carries it');
    expect(draw('#/repositories/github.com/o/r', { repo: null })).toContain('No repository named <bdi>github.com/o/r</bdi>');
    const adv = { query: 'CVE-1', asOf: '2026-12-01T00:00:00Z', completeness: 'complete', total: 2, summary: { affected: 1, notAffected: 1, underInvestigation: 0, unknown: 0, notFound: 0, services: 1, owners: 1, consumers: 0 }, items: [
      { service: '<b>r</b>', serviceKey: 'service:r', revision: { key: 'r@1', version: '1.0.0' }, status: 'affected', severity: 'critical', fixedIn: '1.9.4', packages: [{ name: 'jsonkit', version: '1.9.1' }], runsIn: [{ target: 't', environment: 'prod' }], production: true, runsInTotal: 1, owner: 'pay', consumers: { items: [], total: 0 },
        gates: [{ environment: 'prod', production: true, result: 'Fail', code: 'VulnerabilityBlocksPromotion', message: '1 vulnerability at or above critical: CVE-1', minSeverity: 'critical', maxScanAge: '168h' }] },
      { service: 'l', serviceKey: 'service:l', revision: { key: 'l@1', version: '2.0.0' }, status: 'notAffected', packages: [{ name: 'jsonkit', version: '1.9.1' }], runsIn: [], runsInTotal: 0, consumers: { items: [], total: 0 } }] };
    // the advisory's counts are served (pkg/facts cve.*): the page draws what the facts answer, once they land
    const served: Record<string, [number, string]> = { 'cve.affected': [1, 'service'], 'cve.production': [1, 'service'], 'cve.vex': [1, 'service'], 'cve.owners': [1, 'owner'], 'cve.running': [1, 'service'] };
    api.facts.mockImplementation(async (q: { keys?: string }) => ({ facts: (q.keys ?? '').split(',').map((key) => ({ key, total: served[key]?.[0] ?? 0, known: true, rows: [], unit: served[key]?.[1] ?? 'service', scope: {}, asOf: '' })) }));
    const app0 = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/vulnerabilities/CVE-1'), adv, gates: [{ into: 'prod', th: { severity: 'critical', maxScanAge: '168h' }, rule: '' }] } });
    await settleGated(); const v = document.body.innerHTML, vt = document.body.textContent ?? ''; unmount(app0); document.body.innerHTML = '';
    expect(v).toContain('1 service affected, 1 in production; 1 not affected (VEX)');
    // R15-fields: the gate strip renders the served verdict, its code and words (pkg/delivery VulnerabilityVerdict)
    expect(v).toMatch(/class="vg-b vg-fail" data-code="VulnerabilityBlocksPromotion"/);
    // text diet: the verdict word shows; the gate's message is its tooltip
    expect(v).toContain('title="1 vulnerability at or above critical: CVE-1"');
    expect(vt).toContain('At the gate into prod critical or above, scans no older than 7 days');
    expect(v).toContain('Plan the upgrade');
    expect(vt).toContain('Notify 1 owner');
    expect(v).toContain('&lt;b&gt;r&lt;/b&gt;');
    expect(v).not.toContain('data-arrives');
    const repo = draw('#/repositories/github.com/o/r', { repo: { entity: { kind: 'repository', key: 'github.com/o/r', label: 'github.com/o/r' }, meta, repository: { facts: { caller: 'old', callerReason: '<b>x</b>', provenance: 'attested', plan: { state: 'blocked' }, services: [], servicesTotal: 1 }, services: [{ kind: 'service', key: 's', label: 'pay', status: 'NonCompliant' }], servicesTotal: 1, owners: [{ key: 'o', label: 'payments' }], publishes: [], publishesTotal: 0, runs: [], badges: [] } } });
    expect(repo).toContain('What does it publish, and for whom?');
    expect(repo).toContain('Move to trianalab/pacto@v5');
    // badges: who may show one is dashboard.badges, linked, never a toggle of the address (#600 M15l P11)
    expect(repo).not.toContain('Turn badges');
    expect(repo).toContain('href="#/settings?q=dashboard.badges"');
    expect(repo).not.toContain('shown in the README');
    // the CI step is one instruction shared with Home, and CI publisher trust is linked by its own name (P12)
    expect(repo).toContain(CI_STEP_SAID); expect(repo).not.toMatch(/<p[^>]*>[^<]*pacto ci init/);
    expect(repo).toContain('href="#/build/path/sources/connect?kind=ci&amp;step=2"');
    expect(repo).toContain('&lt;b&gt;x&lt;/b&gt;');
    expect(repo).not.toContain('data-arrives');
    expect(draw('#/build/new?goal=agent&step=2', { map: null })).not.toContain('data-arrives');
    // an environment's name from the published map is text (the ladders' names come from the served ladders fact)
    const h = draw('#/build/advanced', { map: mapOf({ ...ENV, ...meta } as never, '', { environments: [{ name: '<img src=x>' }] }), cat: null });
    expect(h).toContain('&lt;img src=x&gt;');
    expect(h).not.toContain('<img src=x>');
  });

  // #600 M15l: the advisory page's security words and flows, one per finding of the product audit's security group
  it('says the VEX statement is a download, shows the exception on the revision and keeps one CLI line and one Audit log link', async () => {
    const draw = (hash: string, data: object = {}) => { location.hash = hash; const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at(hash), ...data } }); flushSync(); const b = document.body.cloneNode(true) as HTMLElement; unmount(app); document.body.innerHTML = ''; location.hash = ''; return b; };
    const exc = { until: '2026-12-20', signer: 'ana@acme.io', reason: 'not reachable' };
    const adv = { query: 'CVE-1', asOf: '2026-12-01T00:00:00Z', completeness: 'complete', total: 2, summary: { affected: 2, notAffected: 0, underInvestigation: 0, unknown: 0, notFound: 0, services: 2, owners: 1, consumers: 0 }, items: [
      { service: 'pay', serviceKey: 'service:pay', revision: { key: 'pay@1', version: '1.0.0' }, status: 'affected', coveredBy: 'exception', exception: exc, severity: 'critical', packages: [{ name: 'jsonkit', version: '1.9.1' }], runsIn: [{ target: 't', environment: 'prod' }], runsInTotal: 1, owner: 'payments', consumers: { items: [], total: 0 } },
      { service: 'web', serviceKey: 'service:web', revision: { key: 'web@1', version: '2.0.0' }, status: 'affected', severity: 'critical', packages: [{ name: 'jsonkit', version: '1.9.1' }], runsIn: [{ target: 't', environment: 'prod' }], runsInTotal: 1, owner: 'payments', consumers: { items: [], total: 0 } }] };
    const aud = { page: { events: [], total: 0, hidden: 0, registries: [], facets: {}, buckets: [], completeness: 'complete' }, objs: ['pay', 'web'], label: 'CVE-1' };
    const page = draw('#/vulnerabilities/CVE-1', { adv, gates: null, aud });
    const t = page.textContent ?? '';
    // P1: the VEX action says it downloads a document; P5: one noun and one date word
    expect(t).toContain('Download a VEX document');
    expect(t).not.toContain('Record a VEX statement');
    expect(page.innerHTML).toContain('covered by an exception, expires 2026-12-20');
    // P10: one Open in Audit log on the page, the section's, which keeps every event about the services (exceptions too)
    const links = [...page.querySelectorAll('a')].filter((a) => a.textContent === 'Open in Audit log');
    // the drill of the one pattern: the log on the section's filter, carrying the way back
    expect(links.map((a) => new URLSearchParams(a.getAttribute('href')!.split('?')[1]).get('obj'))).toEqual(['pay,web']);
    expect(page.querySelector('[id=v-act]')!.parentElement!.textContent).not.toContain('Open in Audit log');
    // P6: the revision drawer shows the exception and opens its drawer on that exception
    const fit = draw('#/vulnerabilities/CVE-1?focus=svc:pay', { adv, gates: null, aud });
    expect(fit.querySelector('[data-fitexc]')!.textContent).toContain('expires 2026-12-20, signed by ana@acme.io · not reachable');
    expect([...fit.querySelectorAll('[data-fitexc] a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['Change expiry', '#/vulnerabilities/CVE-1?do=exception&exc=update%3Apay'], ['Withdraw', '#/vulnerabilities/CVE-1?do=exception&exc=withdraw%3Apay']]);
    // P13: the exception drawer prints the form's one CLI line; P6: ?exc= opens the form on that exception; P5: expires
    // the bound is the served one (GET /api/field-rules): the drawer is drawn once it landed
    await vi.waitFor(() => expect(fieldRules()).not.toBeNull());
    const d = draw('#/vulnerabilities/CVE-1?do=exception&exc=update:pay', { adv, gates: null, aud });
    const drawer = d.querySelector('.drawer') ?? d;
    expect([...drawer.querySelectorAll('.mono')].filter((x) => /pacto block plan/.test(x.textContent ?? ''))).toHaveLength(1);
    expect(drawer.querySelector('[data-excform]')!.getAttribute('data-excform')).toBe('update');
    expect(drawer.textContent).toContain('Change the expiry on pay');
    expect(drawer.textContent).toContain('Expires (at most 30 days ahead)');
    expect(drawer.textContent).toContain('expires 2026-12-20');
    // P1: each VEX button says it downloads
    const v = draw('#/vulnerabilities/CVE-1?do=vex', { adv: { ...adv, items: adv.items.map((it) => ({ ...it, vex: { status: 'notAffected', justification: 'component_not_present' } })) }, gates: null, aud });
    expect([...v.querySelectorAll('[data-vexedit],[data-vexwd],[data-vexdl]')].map((x) => x.textContent)).toEqual(expect.arrayContaining(['Download a new status', 'Download a withdrawal']));
    expect(v.textContent).toContain('Nothing changes until that scan runs');
  });

  const CAT = { offerings: [{ n: 'xbucket', key: 'offering:xbucket', v: '', prov: 'inferred', pub: 'crossplane', src: 'xbuckets.acme.io', xrd: true, fixed: [], tune: [{ k: 'class', kind: 'enum', vals: ['s', 'm'] }], life: 'unknown', consumers: 0, hidden: 0, requestable: false, ref: 'ghcr.io/acme/xbucket@sha256:aa' }],
    offTotal: 1, inferredOff: 1, golden: [{ n: 'springboot', key: 'template:default/springboot', v: '', prov: 'inferred', pub: 'backstage', sig: '', created: 0, acceptable: true }], gpTotal: 1, asOf: meta.asOf, partial: false, limits: [] };


  it('lists the starter catalog Pacto ships in The catalog and the create flow, as a catalog start', async () => {
    expect(STARTER.filter((x) => x.kind === 'offering').map((x) => x.name)).toEqual(expect.arrayContaining(['postgresql', 'certificate', 'cache', 'observability']));
    expect(STARTER.some((x) => x.kind === 'template')).toBe(true);
    expect(cfStarters('offer').find((x) => x.id === 'cache')).toMatchObject({ src: 'starter', start: { catalog: '' } });
    const decl = { ...CAT.offerings[0], n: 'postgresql', key: 'offering:postgresql', prov: 'declared' };
    // the found offerings listed are the served offerings.found rows (RC12)
    const { serveFacts: serveFound, settle: settleFound } = await import('../facts.testkit.ts');
    serveFound({ 'offerings.found': { total: 1, known: true, rows: ['offering:xbucket'], unit: 'offering' } });
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/catalog'), cat: { ...CAT, offerings: [...CAT.offerings, decl] }, ifaces: [] } });
    flushSync();
    await settleFound();
    const rows = [...document.body.querySelectorAll('[data-bk-starter]')].map((b) => b.getAttribute('data-bk-starter'));
    expect(rows).toContain('certificate');
    expect(rows).not.toContain('postgresql');
    expect(document.body.querySelector('[data-bk-starter="cache"] a.btn')?.getAttribute('href')).toBe('#/build/new?goal=offer&step=1&use=cache');
    // a found XRD is accepted one way only (flow audit C2, D16; U42): its Build page's drawer, behind The catalog door
    expect(document.body.querySelector('[data-bk-accept="xbucket"]')?.getAttribute('href')).toBe('#/build/new?goal=offer&step=1&use=found%3Axbucket');
    unmount(app);
    (sessionStorage.clear(), localStorage.clear());
    const cf = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1&use=cache'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect(document.body.querySelector('[data-cftab="starter"]')?.getAttribute('aria-selected')).toBe('true');
    expect(document.body.querySelector('#cf-ph')?.textContent).toContain('cache');
    // Your own (build-23): I have a chart reads where it lives and continues with the helm wrap it names
    (document.body.querySelector('[data-cftab="own"]') as HTMLButtonElement).click();
    flushSync();
    // No, build it here lists what your clusters can create, so it never ends in a dead end (dead-end, path coverage)
    (document.body.querySelector('[data-cfownmode="build"]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelector('[data-cfown-found]') ?? document.body.querySelector('#cf-own-r a, #cf-own-r button'), 'a way on').not.toBeNull();
    (document.body.querySelector('[data-cftab="own"]') as HTMLButtonElement).click();
    flushSync();
    (document.body.querySelector('[data-cfownmode="have"]') as HTMLButtonElement).click();
    flushSync();
    const ref = document.body.querySelector('[data-cfownref]') as HTMLInputElement;
    // R15-forms: whether the reference reads is the server's chartRef rule (POST /api/field-check), shown at the field
    api.fieldCheck.mockImplementation((async (b: { rule: string; value: string }) => ({ refusals: b.rule === 'chartRef' && !/:\d/.test(b.value) ? [{ code: 'ProducerVersionMissing', path: 'ownRef', message: 'Add a version, for example bitnami/redis:1.0.0. Pacto never follows "latest".' }] : [] })) as never);
    ref.value = 'bitnami/redis'; ref.dispatchEvent(new Event('input')); flushSync();
    // cold test 11 and flow audit B6: the code stays in data (on the line or a child of it), the words name the field
    await vi.waitFor(() => expect(document.body.querySelector('#cf-own-r[data-code], #cf-own-r [data-code]')?.getAttribute('data-code')).toBe('ProducerVersionMissing'));
    expect(document.body.querySelector('#cf-own-r')?.textContent, 'the code stays off the words (flow audit B6)').not.toContain('ProducerVersionMissing');
    ref.value = 'bitnami/redis:19.0.1'; ref.dispatchEvent(new Event('input')); flushSync();
    api.fieldCheck.mockImplementation((async () => ({ refusals: [] })) as never);
    await vi.waitFor(() => expect(document.body.querySelector('[data-cfuseown]')).not.toBeNull());
    (document.body.querySelector('[data-cfuseown]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelector('#cf-ph')?.textContent).toContain('redis');
    unmount(cf);
    (sessionStorage.clear(), localStorage.clear());
    // Add… (build-14): an environment's panel lists the declared offerings it does not have, and one click drafts one there
    const dev = { ...decl, envs: ['dev'], envsPartial: false };
    // the environment's offerings are the server's (pkg/facts environment.offerings): prod has none yet
    resetCore();
    api.facts.mockImplementation(async (q: { keys: string }) => ({ facts: String(q.keys).split(',').map((key) => ({ key, total: 0, known: key === 'environment.offerings', rows: [], unit: 'offering', scope: {}, asOf: '' })) }));
    const b = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path?focus=env:prod'), map: mapOf({ ...ENV, ...meta } as never), cat: { ...CAT, offerings: [dev], offTotal: 1 } } });
    for (let i = 0; i < 3; i++) { await new Promise((r) => setTimeout(r, 0)); flushSync(); }
    const add = [...document.body.querySelectorAll<HTMLButtonElement>('.mp-addto .cv-cl button')].find((x) => x.textContent === 'postgresql')!;
    add.click(); flushSync();
    expect(document.body.querySelector('.mp-addto p[role="status"]')?.textContent).toContain('postgresql is available in prod in this draft.');
    expect(drafts.read<EdDraft>('platform-map', 'platform')!.value.avail).toEqual({ prod: ['postgresql'] });
    unmount(b);
    (sessionStorage.clear(), localStorage.clear());
  });

  // cold test dead ends (maintainer, 2026-12-17): Offer to teams > Your own > No, build it here lists what the clusters can
  // create (the kinds a producer defines), or says how to get some; golden path > Your own says what a template is and how on
  it('leads Your own forward: what the clusters can create, and what a template is with a way on', () => {
    (sessionStorage.clear(), localStorage.clear());
    const cf = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect([...document.body.querySelectorAll('.crumb a, .crumb span[aria-current]')].map((x) => x.textContent)).toEqual(['Build', 'The catalog', 'Offer to teams']);
    expect(document.body.querySelector('[data-bk-level]')?.getAttribute('data-bk-level')).toBe('2');
    (document.body.querySelector('[data-cftab="own"]') as HTMLButtonElement).click(); flushSync();
    (document.body.querySelector('[data-cfownmode="build"]') as HTMLButtonElement).click(); flushSync();
    // what the clusters can create is brought in from The catalog, never listed a second time here (U42)
    expect(document.body.querySelectorAll('[data-cfbuild] [data-cfpick]')).toHaveLength(0);
    expect(document.body.querySelector('[data-cfbuild] [data-cfbuildgo="bring-in"]')?.getAttribute('href')).toBe('#/build/catalog?open=bring-in');
    unmount(cf); (sessionStorage.clear(), localStorage.clear());
    // nothing the clusters can create: install a producer, never a dead end
    const none = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1'), cat: { ...CAT, offerings: CAT.offerings.map((o) => ({ ...o, xrd: false })) }, releases: [], teams: [] } });
    flushSync();
    (document.body.querySelector('[data-cftab="own"]') as HTMLButtonElement).click(); flushSync();
    (document.body.querySelector('[data-cfownmode="build"]') as HTMLButtonElement).click(); flushSync();
    expect(document.body.querySelector('[data-cfbuild] [data-cfpick]')).toBeNull();
    expect(document.body.querySelector('[data-cfbuildgo="producer"]')?.getAttribute('href')).toBe('#/build/catalog?import=producer');
    unmount(none); (sessionStorage.clear(), localStorage.clear());
    const gp = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=golden-path&step=1'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect([...document.body.querySelectorAll('.crumb a, .crumb span[aria-current]')].map((x) => x.textContent)).toEqual(['Build', 'The catalog', 'Save as a golden path']);
    (document.body.querySelector('[data-cftab="own"]') as HTMLButtonElement).click(); flushSync();
    expect(document.body.querySelector('[data-cfgpown]')?.textContent).toContain('a template: a starter repository');
    expect(document.body.querySelector('[data-cfgpnone] a[target="_blank"]')?.getAttribute('href')).toMatch(/^https:\/\/pacto\.run\/[^/]+\/offer-to-teams\/#golden-path$/);
    // a golden path's planner takes no starter catalog start, so its wizard offers none (round 9 B4)
    expect(document.body.querySelector('[data-cfgpgo="starter"]')).toBeNull();
    expect(document.body.querySelector('[data-cfgpgo="portal"]')?.textContent).toBe('Connect your portal');
    unmount(gp); (sessionStorage.clear(), localStorage.clear());
  });

  it('lists what Pacto found as the start the kernel plans, and parses running releases', () => {
    // R17-12 (RC101): a found offering (an XRD) is picked in the offer wizard itself, the one flow (environments included),
    // planned from its inferred record, never a link away to a drawer of its own
    expect(cfFound('offer', CAT as never).every((p) => !('href' in p))).toBe(true);
    expect(cfAcceptHref('offer', 'xbucket')).toBe('#/build/new?goal=offer&step=1&use=found%3Axbucket');
    expect(cfAcceptHref('golden-path', 'springboot')).toBe('#/build/new?goal=golden-path&step=1&use=springboot');
    expect(cfFound('golden-path', CAT as never)).toMatchObject([{ id: 'springboot', start: { inferred: 'default/springboot' } }]);
    expect(cfFound('offer', null)).toEqual([]);
    // a plain Helm release or a labelled group that serves is found; a GitOps group, a batch job or a lone workload is only Not listed
    const rel = releasesOf([
      { label: 'redis-master', scope: 'cache-ns', secondary: 'StatefulSet', group: { rule: 'helm', namespace: 'cache-ns', name: 'redis', key: 'helm/cache-ns/redis' } },
      { label: 'reports-api', scope: 'reports', secondary: 'Deployment', group: { rule: 'instance', namespace: 'reports', name: 'reports-api', key: 'instance/reports/reports-api' } },
      { label: 'nightly-export', scope: 'shop', secondary: 'CronJob', group: { rule: 'helm', namespace: 'shop', name: 'exporter', key: 'helm/shop/exporter' } },
      { label: 'billing', scope: 'shop', secondary: 'Deployment', group: { rule: 'argocd', namespace: 'shop', name: 'shop', key: 'argocd/shop/shop' } },
      { label: 'k8s:x/shop/Deployment/lone', scope: 'shop', secondary: 'Deployment' },
    ], () => 'hub');
    expect(rel.map((r) => [r.name, r.kind, r.found])).toEqual([['redis', 'helm', true], ['reports-api', 'objects', true], ['exporter', 'helm', false], ['shop', 'objects', false], ['lone', 'objects', false]]);
    expect(cfFound('offer', CAT as never, rel).map((x) => [x.title, x.says, x.tag, x.start])).toEqual([
      ['redis', 'Helm release redis in cache-ns', 'running', { wrap: { kind: 'helm', name: 'redis', namespace: 'cache-ns' } }],
      ['reports-api', 'Kubernetes objects reports-api in reports', 'running', { wrap: { kind: 'objects', name: 'reports-api', namespace: 'reports' } }],
      // R17-12: a found XRD is planned from its inferred record in the same wizard
      ['xbucket', 'defined by Crossplane in your clusters, not offered yet', 'Crossplane', { inferred: 'ghcr.io/acme/xbucket@sha256:aa' }]]);
  });
  it('keys every Found card apart: several XRDs (each starts from {}) and one release read on two clusters (each_key_duplicate)', () => {
    const cat = { ...(CAT as object), offerings: [{ n: 'xbucket', key: 'xrd:a', prov: 'inferred', xrd: true }, { n: 'xqueue', key: 'xrd:b', prov: 'inferred', xrd: true }] };
    const rel = [{ cluster: 'a', ns: 'n', name: 'redis', kind: 'helm', found: true }, { cluster: 'b', ns: 'n', name: 'redis', kind: 'helm', found: true }] as const;
    const keys = cfFound('offer', cat as never, [...rel]).map(cfPickKey);
    expect(keys).toHaveLength(3);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it('reads the catalog, the releases and the teams for a create goal the kernel plans', async () => {
    api.fleetEntities.mockImplementation(async (q: { kinds?: string[] }) => ({ entities: q.kinds?.[0] === 'service' ? [{ label: 'redis-master', key: 't', scope: 'shop', secondary: 'StatefulSet', group: { rule: 'helm', namespace: 'shop', name: 'redis', key: 'helm/shop/redis' } }] : q.kinds?.[0] === 'owner' ? [{ label: 'payments', key: 'o', services: 1 }, { label: 'team/payments', key: 'old' }] : [], count: 0, total: 0, meta }));
    api.audit.mockResolvedValue({ registries: [{ registry: 'ghcr.io/acme', state: 'read', events: 1 }], facets: { kinds: [] }, total: 1, hidden: 0, ...meta });
    api.fleetProviders.mockResolvedValue({ providers: [{ name: 'crossplane-1', cluster: 'production' }, { name: 'crossplane-2', cluster: 'hub' }], ...meta });
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    const p = await loadAt(pages, at('#/build/new?goal=offer&step=1'));
    expect(p.registry).toBe('ghcr.io/acme');
    expect(p.releases).toEqual([{ cluster: 'hub', ns: 'shop', name: 'redis', kind: 'helm', found: true }]);
    expect(p.teams).toEqual(['payments']);
    resetCore(); // a cluster joined: a new snapshot, so one shared clusters read answers again
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [{ name: 'eu-prod', uid: 'e', state: 'approved' }, { name: 'ap-dev', uid: 'p', state: 'pending' }], ...meta });
    const g = await loadAt(pages, at('#/build/new?goal=agent&step=1'));
    expect((g.map as NonNullable<PlatformMap>).ladders.map((l) => l.name)).toEqual(['web']);
  });

  it('opens the one gate panel from Build: the step with its gates, Remove into the draft and the gate block\'s delete (#600 M15i, M15l)', async () => {
    (sessionStorage.clear(), localStorage.clear());
    const EB = { ...ENV, ladders: [{ ...ENV.ladders[0], segments: [{ from: 'dev', to: 'prod', gates: [{ type: 'person', rule: '1 approval', state: 'pass', stages: 1, block: 'two-approvers', group: 'platform' }] }] }] };
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.deliveryEnvironments.mockResolvedValue({ ...EB, ...meta });
    api.blockList.mockResolvedValue({ blocks: [], hidden: 0, pinned: false });
    api.audit.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    // (round 3, item 9) the step's gates are the served ladder.checks of the ladder's step, as GET /api/facts answers it
    api.facts.mockImplementation(async (q: { keys?: string; object?: string }) => ({ facts: (q.keys ?? '').split(',').map((key) => key === 'ladder.checks' && q.object === 'web/dev>prod'
      ? { key, total: 1, known: true, rows: [new URLSearchParams({ type: 'person', rule: '1 approval', state: 'pass', stages: '1', holds: '0', platform: 'true', block: 'two-approvers' }).toString()], unit: 'gate', scope: {}, asOf: '' }
      : { key, total: 0, known: false, rows: [], unit: '', scope: {}, asOf: '' }) }));
    const step = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path?focus=' + encodeURIComponent('env:prod/gate:web:dev>prod')), map: mapOf({ ...EB, ...meta } as never), cat: null } });
    flushSync();
    await vi.waitFor(() => expect(document.body.querySelector('.mt-cgates [data-gopen="web|person"]')).not.toBeNull());
    // the step card is the one step view: its checks in the vocabulary's words, Remove and Add a check into the draft
    expect(document.body.querySelector('.mt-cgates [data-gopen="web|person"]')?.textContent).toContain('Approval');
    await vi.waitFor(() => expect(document.body.querySelector('[data-grm="web|person"]')).not.toBeNull());
    (document.body.querySelector('[data-grm="web|person"]') as HTMLButtonElement).click(); flushSync();
    expect(drafts.read<EdDraft>('platform-map', 'platform')!.value.ladders[0].drop).toEqual({ 'dev>prod': ['person'] });
    expect(api.blockPublish).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(document.body.querySelector('[data-bk-bar]')).not.toBeNull());
    unmount(step); document.body.innerHTML = ''; (sessionStorage.clear(), localStorage.clear());
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path?focus=gb:person'), map: mapOf({ ...EB, ...meta } as never), cat: null } });
    flushSync();
    expect(document.body.querySelector('.mt-card')?.textContent).toContain('on the way into prod in ladder web');
    await vi.waitFor(() => expect(document.body.querySelector('.mt-card [data-del="gateblock:person"]')).not.toBeNull());
    expect(document.body.querySelector('.mt-card [data-grm="web|person"]')?.textContent).toBe('Remove');
    unmount(app);
  });

  it('deleting an environment removes where it ran once the platform map publishes (M13c2)', async () => {
    (sessionStorage.clear(), localStorage.clear());
    const m = mapOf({ ...ENV, environmentNames: ['dev', 'qa', 'prod'], ladders: [ENV.ladders[0], { ...ENV.ladders[0], id: 'data', name: 'data', services: 0, stations: ['dev', 'qa'], segments: [{ from: 'dev', to: 'qa', gates: [{ type: 'check', rule: 'x', state: 'clear', stages: 3, group: 'services' }] }] }], ...meta } as never);
    const d0 = edFrom(m);
    drafts.save('platform-map', 'platform', { envs: d0.envs.filter((e) => e.id !== 'qa'), ladders: d0.ladders.filter((l) => l.id !== 'data') }, { base: { rev: '' }, source: '' });
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockPlan.mockImplementation(async (c: { kind: string; action?: string }) => (c.kind === 'placement' ? { kind: 'placement', intentDigest: 'sha256:p', refusals: [] } : { kind: 'ladder', declarations: 'ladders: []', intentDigest: 'sha256:l', refusals: [] }));
    api.blockPublish.mockResolvedValue({ ref: 'oci://r/x:1' });
    const off = 'reg.io/offerings/vcluster@sha256:' + 'a'.repeat(64);
    api.blockList.mockResolvedValue({ blocks: [{ kind: 'placement', name: 'qa', ref: 'r', values: { environment: 'qa', target: { offering: off } } }], hidden: 0, pinned: false });
    const bar = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path'), map: m, cat: null } });
    flushSync();
    document.body.querySelector<HTMLButtonElement>('[data-bk-bar] [data-cf-review]')!.click();
    await vi.waitFor(() => expect(document.body.querySelector('[data-cf-drawer]')?.textContent).toContain('Delete environment qa'));
    expect(document.body.querySelector('[data-cf-drawer]')?.textContent).toContain('Remove placement qa once the map publishes');
    const pub = () => document.body.querySelector<HTMLButtonElement>('[data-cf-publish]:not([disabled])');
    await vi.waitFor(() => expect(pub()).toBeTruthy());
    pub()!.click();
    await vi.waitFor(() => expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'placement', name: 'qa', action: 'delete' }));
    await vi.waitFor(() => expect(api.blockPublish.mock.calls.map((c) => c[0].kind)).toEqual(['ladder', 'placement']));
    unmount(bar);
  });

  it('an environment on an environment offering names it from its placement and an edit plans the placement again (M13c2)', async () => {
    (sessionStorage.clear(), localStorage.clear());
    const m = mapOf({ ...ENV, ...meta } as never);
    const off = 'reg.io/offerings/vcluster@sha256:' + 'a'.repeat(64), next = 'reg.io/offerings/vcluster@sha256:' + 'b'.repeat(64);
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockList.mockResolvedValue({ blocks: [{ kind: 'placement', name: 'dev', ref: 'r', values: { environment: 'dev', target: { offering: off } } }], hidden: 0, pinned: false });
    api.blockPlan.mockImplementation(async (c: { kind: string }) => ({ kind: c.kind, declarations: 'x', intentDigest: 'sha256:p', refusals: [] }));
    api.audit.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    // its environment panel (#600 M15i) edits where it runs
    const app = mount(EnvPanel, { target: document.body, props: { id: 'dev', map: m, first: 'definition' } });
    const input = () => document.body.querySelector<HTMLInputElement>('[data-led-off="dev"]');
    await vi.waitFor(() => expect(input()?.value).toBe(off));
    expect(document.body.querySelector('[data-led-off="prod"]')).toBeNull();
    // R15-forms: Runs on shows the server's runsOn rule's verdict on what the draft holds, at the field
    api.fieldCheck.mockImplementation((async (b: { rule: string; value: string; path: string }) => ({ refusals: b.rule === 'runsOn' && !b.value.includes('@sha256:') ? [{ code: 'BlockRefNotPinned', path: b.path, message: 'name the environment offering by its digest' }] : [] })) as never);
    input()!.value = 'reg.io/offerings/vcluster:1';
    input()!.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    await vi.waitFor(() => expect(document.body.querySelector('[data-ferr="sel"] [data-refusal][data-code="BlockRefNotPinned"]')).not.toBeNull());
    expect(api.fieldCheck).toHaveBeenCalledWith(expect.objectContaining({ rule: 'runsOn', value: 'reg.io/offerings/vcluster:1', path: 'sel' }));
    input()!.value = next;
    input()!.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    expect(drafts.read<EdDraft>('platform-map', 'platform')!.value.envs[0].off).toBe(next);
    unmount(app);
    document.body.innerHTML = '';
    const plan = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path'), map: m, cat: null } });
    flushSync();
    document.body.querySelector<HTMLButtonElement>('[data-bk-bar] [data-cf-review]')!.click();
    await vi.waitFor(() => expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'placement', name: 'dev', values: { environment: 'dev', target: { offering: next } } }));
    expect(document.body.textContent).toContain('dev runs on the environment offering ' + next);
    unmount(plan);
  });

  it('opens step 1 with the gate note when a later step has nothing picked', () => {
    (sessionStorage.clear(), localStorage.clear());
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=2'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect(document.body.querySelector('#cf-h')?.textContent).toBe('What do you want to offer?');
    expect(document.body.querySelector('.cf-gatenote')).toBeTruthy();
    expect([...document.body.querySelectorAll('.cf-rail h2')].map((h) => h.textContent)).toEqual(['Teams will see', 'One request creates', 'Available in', 'Checks']);
    unmount(app);
  });

  // R5-04 (RC50): a template Pacto found is picked like any other start: the same four steps and the one Review and
  // publish, never a Declare modal of its own that closes with no result
  it('picks a template Pacto found into the four steps, with no Declare dialog of its own (R5-04)', () => {
    for (const [goal, id, kind] of [['golden-path', 'springboot', 'golden path']]) {
      (sessionStorage.clear(), localStorage.clear()); ui.dialog = null;
      const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at(`#/build/new?goal=${goal}&step=1`), cat: CAT, releases: [], teams: ['payments'] } });
      flushSync();
      expect(document.body.querySelector(`[data-cfquick="found|${id}"]`), `${kind}: no publish beside the steps`).toBeNull();
      (document.body.querySelector(`[data-cfpick="found|${id}"]`) as HTMLButtonElement).click();
      flushSync();
      expect(ui.dialog, kind).toBeNull();
      expect((document.body.querySelector('[data-cff="name"]') as HTMLInputElement).value, `${kind}: picked for the four steps`).toBe(id);
      unmount(app); document.body.innerHTML = ''; ui.dialog = null;
    }
  });

  it('plans the picked offering through POST /api/block/plan and publishes the plan you reviewed', async () => {
    (sessionStorage.clear(), localStorage.clear());
    api.blockPlan.mockResolvedValue({ kind: 'offering', name: 'xbucket', declarations: 'kind: Offering', intentDigest: 'sha256:i', refusals: [] });
    api.blockPublish.mockResolvedValue({ ref: 'oci://reg/xbucket:0.1.0', draft: true });
    const releases = [{ cluster: 'hub', ns: 'data', name: 'xbucket', kind: 'helm', found: true }];
    const one = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1'), cat: CAT, releases, teams: ['payments'] } });
    flushSync();
    (document.body.querySelector('[data-cfpick="run|xbucket"]') as HTMLButtonElement).click();
    flushSync();
    expect((document.body.querySelector('[data-cff="name"]') as HTMLInputElement).value).toBe('xbucket');
    unmount(one);
    document.body.innerHTML = '';
    // xbucket is published for the first time: it names its owner (OwnerRequired at the Owner field otherwise)
    cfSave({ ...(drafts.all().find((r) => r.kind === 'wizard')?.value as object ?? {}), owner: 'payments' } as never);
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=4'), cat: CAT, releases, teams: [] } });
    // step 4 is the one Review and publish (ChangeFlow, R5-04): its publish button names the version it makes
    await vi.waitFor(() => expect((document.body.querySelector('[data-cf-publish]') as HTMLButtonElement)?.getAttribute('aria-busy')).toBeNull());
    expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'offering', name: 'xbucket', version: '0.1.0', owner: 'payments', start: { wrap: { kind: 'helm', name: 'xbucket', namespace: 'data' } } });
    expect(document.body.querySelector('[data-cf-publish]')!.textContent).toBe('Publish xbucket 0.1.0');
    (document.body.querySelector('[data-cf-publish]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(document.body.querySelector('[data-cf-result]')).not.toBeNull());
    expect(api.blockPublish).toHaveBeenCalledWith(expect.objectContaining({ kind: 'offering', intentDigest: 'sha256:i' }));
    expect(document.body.querySelector('[data-cf-result]')!.getAttribute('data-cf-result')).toBe('Needs a second signature');
    expect(document.body.querySelector('[data-cf-result]')!.textContent).toContain('reg/xbucket:0.1.0');
    unmount(four);
  });

  // round 9 B4: a wizard lists only the choices its own review accepts. Step 1's tabs are the starts the kind's planner
  // takes (block.KindSpec.Starts, mirrored by pkg/dashboard TestBlockStartsMirror), and a refusal names the control
  // that fixes it by its path, never by words of its own
  it('lists only the starts its review plans, and links a refused start to step 1', async () => {
    const starts = BLOCK_STARTS as Record<string, string[]>;
    expect(starts['golden-path']).not.toContain('catalog');
    expect(cfTabs('golden-path')).toEqual(['found', 'own']);
    expect(cfStarters('golden-path')).toEqual([]);
    expect(cfTabs('offer')).toEqual(['found', 'starter', 'iface', 'own']);
    for (const g of ['offer', 'golden-path']) for (const t of cfTabs(g)) {
      const picks = t === 'found' ? cfFound(g, CAT as never) /* R17-12: every found card plans here, an XRD too */ : t === 'starter' ? cfStarters(g) : t === 'own' ? [g === 'offer' ? cfChartPick('bitnami/redis:19.0.1') as never : cfOwnPick('default/springboot')] : [];
      for (const p of picks) expect(starts[g === 'offer' ? 'offering' : 'golden-path'], `${g} ${t}`).toContain(Object.keys((cfChange({ ...cfNew(g), name: 'x', pick: p }) as { start?: object }).start ?? {})[0]);
    }
    expect([cfStepOf('start'), cfStepOf('start.inferred'), cfStepOf(''), cfStepOf('version'), cfStepOf('owner'), cfStepOf('adapters.prod.ref'), cfStepOf('somewhere.else')].map((x) => x.step)).toEqual([1, 1, 1, 2, 3, 3, 4]);
    const gp = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=golden-path&step=1'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect([...document.body.querySelectorAll('[data-cftab]')].map((x) => x.getAttribute('data-cftab'))).toEqual(['found', 'own']);
    expect(document.body.querySelector('#cf-h + p')?.textContent).toBe('Pick a template Pacto found or your own template.'); // audit r3 W39: a sentence that reads
    unmount(gp); (sessionStorage.clear(), localStorage.clear());
    cfSave({ ...cfNew('golden-path'), name: 'springboot', owner: 'payments', pick: cfFound('golden-path', CAT as never)[0] } as never);
    api.blockPlan.mockRejectedValue(Object.assign(new ApiError(422, 'the demo plans a golden path only from a template your catalog holds, as start inferred', 'TemplateNotFound'), { path: 'start' }));
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=golden-path&step=4'), cat: CAT, releases: [], teams: [] } });
    await vi.waitFor(() => expect(document.body.querySelector('[data-cfplanerr="pick"] a')?.getAttribute('href')).toBe('#/build/new?goal=golden-path&step=1'));
    // the summary counts the refusal as a thing to fix, never as a check that waits for choices
    expect(document.body.querySelector('.cf-checks p')?.textContent).toContain('Things to fix');
    expect(document.body.querySelector('.cf-checks p')?.textContent).not.toContain('waits for your choices');
    unmount(four);
  });

  it('shows the refusal a plan answers and keeps Publish off', async () => {
    cfSave({ ...cfNew('offer'), name: 'xbucket', owner: 'payments', pick: cfFound('offer', CAT as never, [{ cluster: 'hub', ns: 'data', name: 'xbucket', kind: 'helm', found: true }])[0] } as never);
    api.blockPlan.mockRejectedValue(new ApiError(422, 'xbucket 0.1.0 is not above the newest', 'VersionConflict'));
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=4'), cat: CAT, releases: [], teams: [] } });
    await vi.waitFor(() => expect(document.body.querySelector('#cf-blk [data-code]')?.getAttribute('data-code')).toBe('VersionConflict'));
    expect(document.body.querySelector('#cf-blk')?.textContent).toContain('xbucket 0.1.0 is not above the newest');
    // the one Review and publish keeps Publish off with the reason beside it while the plan refuses
    await vi.waitFor(() => expect((document.body.querySelector('[data-cf-publish]') as HTMLButtonElement).disabled).toBe(true));
    unmount(app);
  });

  it('keeps a found offering\'s Accept in the offer wizard, and refuses a name already declared (#600 M15l D1, D2, D14; U42)', async () => {
    cfSave({ ...cfNew('offer'), name: 'cache', pick: cfStarters('offer').find((x) => x.id === 'cache'), tab: 'starter' } as never);
    ui.dialog = null;
    location.hash = '#/build/new?goal=offer&step=1&use=xbucket&from=palette';
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1&use=xbucket&from=palette'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    // R17-12 (RC101): accepting a found offering is the offer wizard itself: the address stays and the found offering is picked
    await vi.waitFor(() => expect(location.hash).toBe('#/build/new?goal=offer&step=1&use=xbucket&from=palette'));
    expect(ui.dialog).toBeNull();
    // one path to review: nothing publishes with defaults past the version and owner steps
    expect(document.body.querySelector('[data-cfquick]')).toBeNull();
    unmount(app);
    const d = { ...cfNew('golden-path'), name: 'springboot', pick: cfFound('golden-path', CAT as never)[0] };
    // R15-forms (survivor 2): a name the catalog holds is the server name rule's NameTaken and a first publish's owner the
    // plan's OwnerRequired: the draft carries no verdict of its own to judge here
    expect(cfChange(d)).toMatchObject({ kind: 'golden-path', name: 'springboot' });
  });

  it('marks a starter already in the catalog before the pick and opens its page instead (path coverage, root cause 3)', async () => {
    cfSave({ ...cfNew('offer'), tab: 'starter', tried: { 1: true } } as never);
    // the starter groups are served (pkg/facts starter.groups, starter.offerings over catalog/starter)
    const { serveFacts } = await import('../facts.testkit.ts');
    (api as unknown as { facts: unknown }).facts = vi.fn();
    serveFacts({ 'starter.groups': { total: 1, known: true, rows: ['data Data'], unit: 'group' }, 'starter.offerings|||||data': { total: 4, known: true, rows: ['postgresql', 'cache', 'bucket', 'queue'], unit: 'offering' } });
    api.fleetEntities.mockImplementation(async (q: { text?: string; consumable?: boolean; declaration?: string }) => ({ entities: q.text === 'cache' && !q.consumable && !q.declaration ? [{ label: 'cache', key: 'offering:cache' }] : [], count: 0, total: 0, meta }));
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    await vi.waitFor(() => expect(document.body.querySelector('[data-cfheld="cache"]')).not.toBeNull());
    const held = document.body.querySelector<HTMLAnchorElement>('[data-cfheld="cache"]')!;
    expect(held.getAttribute('href')).toBe('#/offerings/cache');
    expect(held.textContent).toContain('Already in your catalog');
    expect(document.body.querySelector('[data-cfpick="starter|cache"]')).toBeNull();
    // a starter not in the catalog still picks, and no later step's mistake (a first publish's owner) shows at the pick
    document.body.querySelector<HTMLButtonElement>('[data-cfpick="starter|bucket"]')!.click(); flushSync();
    await vi.waitFor(() => expect(document.body.querySelector('[data-cfdeclared]')?.getAttribute('data-cfdeclared')).toBe('false'));
    expect(document.body.textContent).not.toMatch(/OwnerRequired|name the team that owns it/);
    unmount(app); (sessionStorage.clear(), localStorage.clear());
  });

  it('says why Continue with this template waits on a golden path\'s Your own (path coverage, root cause 5)', () => {
    cfSave({ ...cfNew('golden-path'), tab: 'own' } as never);
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=golden-path&step=1'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    const go = document.body.querySelector<HTMLButtonElement>('[data-cfuseown]')!;
    expect(go.disabled).toBe(true);
    expect(document.getElementById(go.getAttribute('aria-describedby')!)!.textContent).toBe('Type where the template is first.');
    unmount(app); (sessionStorage.clear(), localStorage.clear());
  });

  it('builds an offering from an interface: the interface pinned and the adapter each environment binds, as pacto block plan --implements --set (13b-2)', () => {
    const picks = cfIfaces([{ n: 'queue', key: 'queue', v: '1.0.0', cat: 'messaging', fam: 'queue', adapters: ['catalog/queue-nats-jetstream'], offerings: ['queue'] }, { n: 'lonely', key: 'l', v: '', cat: '', fam: '', adapters: [], offerings: [] }]);
    expect(picks.map((p) => [p.src, p.id, p.tag])).toEqual([['iface', 'queue', 'messaging · queue']]);
    // audit r3 W39 detector: interface cards never repeat one description with only the name changed
    expect(picks[0].says).toBe('adapters here: queue-nats-jetstream; offered as queue');
    const many = cfIfaces(Array.from({ length: 17 }, (_, i) => ({ n: `i${i}`, key: `i${i}`, v: '', cat: '', fam: '', adapters: [`a/x${i}`], offerings: [] })));
    expect(new Set(many.map((p) => p.says.replaceAll(p.id, ''))).size, 'each says what sets it apart').toBe(17);
    const d = { ...cfNew('offer'), pick: picks[0], name: 'orders-queue', owner: 'platform', ifaceRef: 'oci://r/interfaces/queue@sha256:a' };
    // R15-forms: the adapter's presence is the step's required() (CfView), never a rule here
    const done = { ...d, adapters: { '': 'oci://r/adapters/queue/nats@sha256:b', prod: 'oci://r/adapters/queue/nats@sha256:b', test: '' } };
    expect(cfChange(done)).toEqual({ kind: 'offering', name: 'orders-queue', version: '0.1.0', owner: 'platform',
      edit: { implements: 'oci://r/interfaces/queue@sha256:a', adapter: 'oci://r/adapters/queue/nats@sha256:b', 'adapters.prod.ref': 'oci://r/adapters/queue/nats@sha256:b' } });
    expect(cfYaml(done)).toContain('edit:\n  implements: "oci://r/interfaces/queue@sha256:a"');
  });

  it('names the starter catalog an offering came from, and the platform\'s own one of a starter\'s name replaces it (13b-2)', () => {
    expect(starterNote({ n: 'queue', prov: 'declared', from: ['starter-catalog'] }), 'its chip names the catalog').toBe('');
    expect(starterNote({ n: 'postgresql', prov: 'declared' })).toBe("Your platform's own: it replaces the Pacto starter catalog's one.");
    expect(starterNote({ n: 'redis', prov: 'declared' })).toBe('');
    expect(starterNote({ n: 'queue', prov: 'inferred' })).toBe('');
  });

  it('gives the interface, adapter, producer and catalog their one Add to the catalog from a reference in The catalog, and links starters to a remote catalog (#600 M15l D3, D13)', () => {
    (sessionStorage.clear(), localStorage.clear());
    expect(goalOf(new URLSearchParams({ goal: 'adapter' }))).toBeUndefined();
    expect(cfGoalHref('adapter')).toBe('#/build/catalog?import=adapter');
    // r4 C15: Create a service opens the builder's one chooser, golden paths and From scratch together
    expect(cfGoalHref('service')).toBe('#/build/service?from=build');
    const o1 = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/catalog'), cat: CAT, ifaces: [{ n: 'queue', key: 'queue', v: '1.0.0', cat: '', fam: '', adapters: [], offerings: [] }] } });
    flushSync();
    expect(document.body.querySelector('[data-bk-import="adapter"] [data-icopen="adapter"]')).not.toBeNull();
    expect(document.body.querySelector('[data-bk-import="catalog"] [data-catopen]')).not.toBeNull();
    expect(document.body.querySelector('[data-bk-import="producer"] a')?.getAttribute('href')).toBe('#/build/path/sources?focus=src:crossplane&install=1');
    expect([...document.body.querySelectorAll('[data-bk-ref-kind]')].map((x) => x.getAttribute('data-bk-ref-kind'))).toEqual(['interface', 'adapter', 'producer', 'catalog']);
    // cold test 11 C24: Interfaces and adapters lists each interface with what builds it and what uses it
    expect(document.body.querySelector('[data-bk-iface="queue"]')?.textContent).toContain('no adapter builds it yet · used by no offering yet');
    unmount(o1); document.body.innerHTML = '';
    const o = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    (document.body.querySelector('[data-cftab="starter"]') as HTMLButtonElement).click(); flushSync();
    expect(document.body.querySelector('[data-cfremote]')?.getAttribute('href')).toBe('#/build/catalog?import=catalog');
    unmount(o);
  });

  it('says where each registry version runs from the digest each Stage runs, partial when the Stages read is', () => {
    const r = runsOf({ environments: [{ environment: 'prod', pointer: 'sha256:a' }, { environment: 'prod', pointer: 'sha256:a' }, { environment: 'test', pointer: 'sha256:a' }, { environment: 'dev' }], completeness: 'partial' });
    expect(r).toEqual({ by: { 'sha256:a': ['prod', 'test'] }, partial: true });
    expect(runsOf({ environments: null, completeness: 'complete' })).toEqual({ by: {}, partial: false });
    expect(runsOf({ environments: [{ environment: 'prod', pointer: 'sha256:d', contractRef: 'oci://r/acme/pay@sha256:c' }], completeness: 'complete' }).by).toEqual({ 'sha256:d': ['prod'], 'sha256:c': ['prod'] });
  });

  it('forks the registry into one repository per artifact kind and folds referrers into records', () => {
    expect(reposOf([{ value: 'contract', count: 9 }, { value: 'signature', count: 4 }, { value: 'decision', count: 2 }, { value: 'offering', count: 1 }]).map((r) => [r.k, r.t, r.count]))
      .toEqual([['contract', 'Contracts', 9], ['offering', 'Offerings', 1], ['records', 'Records and evidence', 6]]);
    expect(repoPath([{ registry: 'ghcr.io', repository: 'acme/billing', object: 'billing', kind: 'contract' }, { registry: 'ghcr.io', repository: 'acme/invoices', object: 'invoices', kind: 'contract' }])).toBe('ghcr.io/acme/<service>');
    expect(repoPath([{ registry: 'r', repository: 'platform/map', kind: 'ladder' }])).toBe('r/platform/map');
  });

  it('reads where a chart lives into the helm wrap the kernel plans, and asks for a version (build-23)', () => {
    expect((cfChartPick('bitnami/redis:19.0.1') as { start: unknown }).start).toEqual({ wrap: { kind: 'helm', chart: 'redis', chartVersion: '19.0.1', repository: 'bitnami' } });
    expect((cfChartPick(' oci://ghcr.io/acme/producers/objectstore:v1.2.0 ') as { start: unknown }).start).toEqual({ wrap: { kind: 'helm', chart: 'objectstore', chartVersion: '1.2.0', repository: 'oci://ghcr.io/acme/producers' } });
    // whether a reference reads is the server's chartRef rule (the field shows it): one with no version is no pick here
    expect(cfChartPick('bitnami/redis')).toBeNull();
    expect(cfChartPick('redis')).toBeNull();
  });
  it('takes a gate off a step in the draft, and names the gate block an edit plans (M13c2)', () => {
    const m = mapOf({ ...ENV, ...meta } as never);
    const g = edFrom(m); const onStep = () => edGraph(m, g).ladders[0].gates['dev>prod'].map((x) => x.type);
    expect(onStep()).toEqual(['approval']);
    edDropGate(g, 'web', 'dev>prod', 'approval');
    expect(onStep()).toEqual([]);
    expect(edDiff(m, g)).toEqual(['Remove the approval gate from web: dev → prod']);
    expect((mapDoc(edGraph(m, g), g).ladders as { gates?: unknown }[])[0].gates).toBeUndefined();
    // the gate block a step's gate is, and the rule its edit starts from; a gate no block sets has none
    // RC10: from the threshold the server serves, never the rule's words; a figure it does not declare starts empty
    expect(gateEdit({ type: 'readiness', threshold: { minScore: 85 } })).toEqual({ name: 'readiness', rule: { t: 'readiness', min: 85 } });
    expect(gateEdit({ type: 'readiness' })).toEqual({ name: 'readiness', rule: { t: 'readiness', min: undefined } });
    expect(gateEdit({ type: 'person', block: 'two-approvers' })).toEqual({ name: 'two-approvers', rule: { t: 'approval', n: 1, who: '' } });
    expect(gateEdit({ type: 'impact' })?.rule.t).toBe('impact');
    for (const t of ['check', 'verify', 'soak', 'vuln', 'waves']) expect(gateEdit({ type: t })).toBeNull();
    // a progressive gate block: its waves, wait and budget, as the served threshold's fields
    expect(gateEdit({ type: 'waves', block: 'rollout', threshold: { waves: 3, sizes: ['10%', '50%'], wait: '10m', budgetMin: 20 } }))
      .toEqual({ name: 'rollout', rule: { t: 'progressive', waves: '10,50,100', wait: '10m', budget: 20 } });
    expect(gateEdit({ type: 'waves', block: 'r', threshold: { waves: 4 } })?.rule).toMatchObject({ waves: '25,50,75,100', wait: '', budget: null });
    expect(gateEdit({ type: 'waves', block: 'r' })?.rule).toMatchObject({ waves: '', wait: '', budget: null });
  });
  it('keeps the gates of a ladder on the steps it still takes when an environment leaves its path', () => {
    const m = mapOf({ ...ENV, ...meta } as never);
    const end = edFrom(m); end.ladders[0].path = end.ladders[0].path.filter((x) => x !== 'prod');
    // the step into prod is gone with prod: its gates are not written onto a step the ladder no longer takes
    expect(edGraph(m, end).ladders[0].gates).toEqual({});
    const mid = edFrom(m); mid.ladders[0].path = ['dev', 'staging', 'prod']; mid.envs.push({ id: 'staging', name: 'staging' });
    const was = { ...m, ladders: m.ladders.map((l) => ({ ...l, path: ['dev', 'staging', 'prod'], gates: { 'staging>prod': l.gates['dev>prod'] } })) };
    // a gate guards the way into its environment: with staging gone, the step into prod is dev → prod again
    mid.ladders[0].path = ['dev', 'prod'];
    expect(edGraph(was, mid).ladders[0].gates['dev>prod'].map((x) => x.type)).toEqual(['approval']);
    // an environment the create flow puts after dev takes the gates into prod onto its own step (block names, as written)
    expect(onSteps({ 'dev>prod': ['release'] }, ['dev', 'perf', 'prod'])).toEqual({ 'perf>prod': ['release'] });
  });
  it('keeps the name of each gate block the platform map names when it plans the map again', () => {
    const m = mapOf({ ...ENV, gateBlocksRead: true, ladders: [{ ...ENV.ladders[0], segments: [{ from: 'dev', to: 'prod', stages: 1, gates: [{ type: 'person', rule: 'A person approves', state: 'clear', stages: 1, block: 'two-approvers', group: 'platform' }, { type: 'verify', rule: 'Verified', state: 'clear', stages: 1, group: 'after' }] }] }], ...meta } as never);
    expect((mapDoc(m).ladders as { gates?: Record<string, string[]> }[])[0].gates).toEqual({ 'dev>prod': ['two-approvers'] });
  });
  it('edits the ladders as a draft whose refusals are the server plan\'s, shown at the field, and plans the rest', async () => {
    const m = mapOf({ ...ENV, environmentNames: ['dev', 'staging', 'prod'], ladders: [{ ...ENV.ladders[0], stations: ['dev', 'staging', 'prod'] }, { ...ENV.ladders[0], id: 'data', name: 'data', services: 0, stations: ['dev', 'prod'] }], ...meta } as never);
    const d = edFrom(m);
    const x = { envs: [...d.envs, { id: 'new-1', name: 'Bad Name' }], ladders: [{ ...d.ladders[0], path: ['dev'] }, d.ladders[1]] };
    expect(edDiff(m, x)).toEqual(['Add environment Bad Name', 'Ladder web: dev']);
    expect(edGraph(m, x).rungs.find((r) => r.id === 'prod')?.ups).toEqual(['dev']);
    // a step into an environment the draft deleted stays in the document the plan judges (LadderNotLinear at its path)
    const gone = { envs: d.envs.filter((e) => e.id !== 'staging'), ladders: d.ladders };
    expect((mapDoc(edGraph(m, gone), gone).ladders as { path: string[] }[])[0].path).toEqual(['dev', 'staging', 'prod']);
    // the rules are written as assignments, as the person set them: an empty one is the document schema's refusal
    const r = { envs: d.envs, ladders: [{ ...d.ladders[0], rule: { k: 'default' as const } }, { ...d.ladders[1], rule: { k: 'domain' as const, v: 'data' } }] };
    expect(mapDoc(edGraph(m, r), r).assignments).toEqual([{ ladder: 'web', default: true }, { ladder: 'data', domain: 'data' }]);
    expect(edDiff(m, r)).toEqual(['web takes everything else', 'data takes domain = data']);
    // Add to… (build-14): an environment's whole offerings list once the draft adds one there, written under it
    const a = { ...d, avail: { prod: ['postgres', 'redis'] } };
    expect(mapDoc(edGraph(m, a), a).environments).toContainEqual({ name: 'prod', offerings: ['postgres', 'redis'] });
    expect(edDiff(m, a)).toEqual(['Offerings in prod: postgres, redis']);
    // Runs on (D-16.6): a label=value selector, matched against the clusters' labels, said in the diff
    const sel = { ...d, envs: d.envs.map((e) => (e.id === 'prod' ? { ...e, sel: 'region=eu' } : e)) };
    expect(edDiff(m, sel)).toEqual(['prod runs on region=eu']);
    expect(selMatch('region=eu', ['a', 'b'], new Map([['a', { region: 'eu' }], ['b', { region: 'us' }]]))).toEqual(['a']);

    (sessionStorage.clear(), localStorage.clear());
    // the platform map plan of the draft: LadderInUse at the ladder services follow, the server's (internal/app laddersUsed)
    api.blockPlan.mockImplementation(async (c: { values?: { ladders?: { name: string }[] } }) => {
      if (c.values?.ladders?.some((l) => l.name === 'web')) return { kind: 'ladder', declarations: 'x', intentDigest: 'sha256:p', refusals: [] };
      return { kind: 'ladder', declarations: 'x', intentDigest: 'sha256:p', refusals: [{ code: 'LadderInUse', path: 'ladders.web', message: 'ladder web is followed by 2 services: assign them another ladder first' }] };
    });
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockList.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/path?focus=ladder:web'), map: m, cat: null } });
    flushSync();
    expect(document.body.querySelector<HTMLSelectElement>('[data-ld-rk="web"]')?.value).toBe('');
    const web = () => [...document.body.querySelectorAll('.ladp .ed-path > li.ed-chip > .t1')].map((x) => x.textContent);
    (document.body.querySelector('[aria-label="Move dev later"]') as HTMLButtonElement).click();
    flushSync();
    expect(web()).toEqual(['staging', 'dev', 'prod']);
    expect(drafts.read<EdDraft>('platform-map', 'platform')!.value.ladders[0].path).toEqual(['staging', 'dev', 'prod']);
    // Delete ladder goes into the draft; the platform map plan refuses it while services follow it (LadderInUse), which
    // the one Review and publish shows
    (document.body.querySelector('[data-ld-del="web"]') as HTMLButtonElement).click();
    flushSync();
    expect(drafts.read<EdDraft>('platform-map', 'platform')!.value.ladders.map((l) => l.id)).toEqual(['data']);
    document.body.querySelector<HTMLButtonElement>('[data-bk-bar] [data-cf-review]')!.click();
    await vi.waitFor(() => expect(document.body.querySelector('[data-cf-drawer] [data-refusal][data-code="LadderInUse"]')).not.toBeNull());
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'ladder', name: 'platform-map' }));
    expect(document.body.textContent).toContain('Delete ladder web');
    unmount(app);
  });
});

describe('platform map words (#600 M15c)', () => {
  it('a step that names a published gate block opens the gate type the Stages draw it as', () => {
    expect(gateBlocksOf([{ name: 'rollout', values: { type: 'progressive' } }, { name: 'sec', values: { type: 'vulnerability' } }, { name: 'x' }])).toEqual({ rollout: 'waves', sec: 'vuln' });
  });
  it('names the default ladder a new service follows and the rules that assign another, unknown without a map', () => {
    const m = { rungs: [{ id: 't', name: 'test' }, { id: 'p', name: 'prod' }], ladders: [{ id: 'test-prod', name: 'test-prod', path: ['t', 'p'] }], gates: [], asOf: '', completeness: '', rules: { 'test-prod': { k: 'default' }, eu: { k: 'domain', v: 'payments' } } } as unknown as PlatformMap;
    // plain words (cold test 2, C11): the environments in order, never "ladder test-prod" or "rules on the platform map"
    expect(followsWords(m)).toBe('Publishing delivers nothing: once you choose where it runs, its versions move through test, then prod. A team, domain or label can have an order of its own.');
    expect(followsWords({ ...m!, ladders: [] })).toBe('Publishing delivers nothing: once you choose where it runs, its versions move through the environments in the order named test-prod. A team, domain or label can have an order of its own.');
    expect(followsWords({ ...m!, rules: { eu: { k: 'domain', v: 'payments' } } } as PlatformMap)).toBe('No order of environments is set for every new service: it follows the one its team, domain or label has, and none otherwise.');
    expect(followsWords(null)).toBeNull();
  });
});

describe('one environment editor (#600 M15i)', () => {
  const d0 = () => ({ envs: [{ id: 'dev', name: 'dev' }, { id: 'prod', name: 'prod' }, { id: 'lab', name: 'lab' }], ladders: [{ id: 'web', name: 'web', path: ['dev', 'prod'] }] });
  it('renames, places, retires and deletes an environment in the draft, as the person did it (the server judges)', () => {
    const x = d0();
    // R15-forms: the name, Runs on and delete are the server's to judge (POST /api/field-check, the platform map plan)
    edRenameEnv(x, 'dev', ' develop ');
    expect(x.envs[0].name).toBe('develop');
    edRunsOn(x, 'lab', 'reg.io/offerings/vcluster:1');
    expect(x.envs[2]).toEqual({ id: 'lab', name: 'lab', sel: undefined, off: 'reg.io/offerings/vcluster:1' });
    edRunsOn(x, 'lab', 'region=eu');
    expect(x.envs[2]).toEqual({ id: 'lab', name: 'lab', sel: 'region=eu', off: undefined });
    edRetireEnv(x, 'prod');
    expect(x.ladders[0].path).toEqual(['dev']);
    edDeleteEnv(x, 'prod');
    expect(x.envs.map((e) => e.id)).toEqual(['dev', 'lab']);
    expect(edAddEnv(x)).toBe('new-1');
  });
  it('opens the definition first in Build and the live state first elsewhere, with the same fields', async () => {
    (sessionStorage.clear(), localStorage.clear());
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockList.mockResolvedValue({ blocks: [], hidden: 0, pinned: false });
    api.audit.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    const m = mapOf({ ...ENV, ...meta } as never);
    for (const first of ['definition', 'live'] as const) {
      const app = mount(EnvPanel, { target: document.body, props: { id: 'dev', map: m, first } });
      flushSync();
      expect(document.body.querySelector<HTMLDetailsElement>('.envp-def')!.open).toBe(first === 'definition');
      expect(document.body.querySelector<HTMLDetailsElement>('.envp-live')!.open).toBe(first === 'live');
      expect(document.body.querySelector('[data-env-name="dev"]')).not.toBeNull();
      expect(document.body.querySelector('.envp-live')!.textContent).toMatch(/Changes here (…|unknown)/);
      unmount(app);
      document.body.innerHTML = '';
    }
  });
});

// Audit r3 W02 (RC46): the platform map draft is keyed to the published map it edits. One edit is one unsaved change, an
// ask keeps the draft as the open one the next ask adds to (nothing dropped, nothing counted twice), a map published
// again since re-bases every edit, and a publish clears it.
describe('the platform map draft store (W02, RC46)', () => {
  beforeEach(() => (sessionStorage.clear(), localStorage.clear()));
  const base = () => mapOf({ ...ENV, environmentNames: ['dev', 'test', 'prod'], ladders: [{ ...ENV.ladders[0], stations: ['dev', 'test', 'prod'] }], ...meta } as never);
  const insert = (d: EdDraft, id: string, after: string) => { d.envs.push({ id, name: id }); const l = d.ladders[0]; l.path.splice(l.path.indexOf(after) + 1, 0, id); };

  it('says one edit once, counts only what is not asked yet and adds the next ask to the open draft', () => {
    const m = base();
    const d = edLoad(m);
    insert(d, 'new-1', 'test'); edSave(d);
    expect(edDiff(m, d)).toEqual(['Add environment new-1 to web after test']);
    expect(edPending(m, d, edAskedDraft())).toHaveLength(1);
    edAsked(d);
    const again = edLoad(m);
    expect(again.envs.map((e) => e.id)).toContain('new-1'); // the asked environment stays: the page never focuses a missing one
    expect(edPending(m, again, edAskedDraft())).toEqual([]);
    insert(again, 'new-2', 'new-1'); edSave(again);
    expect(edPending(m, again, edAskedDraft())).toEqual(['Add environment new-2 to web after new-1']);
    expect(edDiff(m, again)).toHaveLength(2); // the second ask's summary holds both
    edSave(null);
    expect(edLoad(m).envs.map((e) => e.id)).not.toContain('new-1');
  });

  it('a ladder the draft deletes is still found for its panel, from the published map (ladderAt)', () => {
    const m = base(); const d = edLoad(m); const id = d.ladders[0].id;
    edDeleteLadder(d, id);
    expect(edGraph(m, d).ladders.some((l) => l.id === id)).toBe(false);
    expect(ladderAt(edGraph(m, d), m, id)?.id).toBe(id);
    expect(ladderAt(edGraph(m, d), m, 'no-such')).toBeNull();
  });
  it('re-bases every edit onto a map published again since', () => {
    const m = base();
    const d = edLoad(m); insert(d, 'new-1', 'test'); d.envs = d.envs.filter((e) => e.id !== 'dev'); d.ladders[0].path = d.ladders[0].path.filter((p) => p !== 'dev'); edSave(d);
    const moved = mapOf({ ...ENV, environmentNames: ['dev', 'test', 'prod', 'qa'], ladders: [{ ...ENV.ladders[0], stations: ['dev', 'test', 'prod'] }, { ...ENV.ladders[0], id: 'data', name: 'data', stations: ['qa', 'prod'], segments: [] }], ...meta } as never);
    const r = edLoad(moved);
    expect(r.envs.map((e) => e.id).sort()).toEqual(['new-1', 'prod', 'qa', 'test']);
    expect(r.ladders.map((l) => l.path)).toEqual([['test', 'new-1', 'prod'], ['qa', 'prod']]); // the new ladder follows the map
    expect(edRebase(edLoad(moved), edLoad(moved), edLoad(moved))).toEqual(edLoad(moved)); // nothing edited, nothing moves
  });
});

// R16-07 (RC46): a create flow is one draft. A pick of another source replaces the draft the toast says it replaced: one
// record is left, the new source's, and the Undo that saves the old draft again leaves the old one alone
it('a create flow repicked from another source keeps one draft, the one it shows (R16-07)', () => {
  localStorage.clear();
  const gp = (n: string) => ({ n, key: `template:default/${n}`, v: '', prov: 'inferred', pub: 'backstage', sig: '', created: 0, acceptable: true });
  const [a, b] = cfFound('golden-path', { offerings: [], golden: [gp('springboot'), gp('objectstore')] } as never);
  cfSave({ ...cfNew('golden-path'), name: 'a', owner: 'payments', pick: a } as never);
  cfSave({ ...cfNew('golden-path'), name: 'b', owner: 'payments', pick: b } as never);
  const left = () => drafts.all().filter((r) => r.kind === 'wizard').map((r) => r.source);
  expect(left()).toEqual([`${b.src}:${b.id}`]);
  cfSave({ ...cfNew('golden-path'), name: 'a', owner: 'payments', pick: a } as never);
  expect(left()).toEqual([`${a.src}:${a.id}`]);
});
