import { CI_STEP } from '../../kit/vocab.ts';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const api = vi.hoisted(() => ({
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
}));
vi.mock('../../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../../lib/api.ts')>()), api }));

import { setValuesOf, setShow, setYaml, valueAt, diffOf, versionOf, fieldMap, restOf, SETI, SETG, type SetDecl } from './settings.ts';
import SCHEMA from '../../../../../../block/schema/settings.schema.json';
const SETG_N = SETG.length;
import { onSteps, ladderChange, STARTER, cfStarters, starterGroups, runsOf, edFrom, edTryPath, edErrors, edDiff, edGraph, edAddGate, stepOf, goalOf, mapOf, mapYaml, mapDoc, availOf, rulesOf, gateBlocksOf, followsWords, selMatch, cfFound, cfChartPick, releasesOf, cfErrs, cfNew, edRenameEnv, edRunsOn, edPlacements, type EdDraft, edRetireEnv, edDeleteEnv, edAddEnv, reposOf, splitOfferings, repoPath, repoRows, planWord, callerWord, badgeLine, type PlatformMap, edDropGate, gateEdit } from './arrives.ts';
import { ApiError } from '../../../lib/api.ts';
import { ui } from '../../ui.svelte.ts';
import Frame from '../../Frame.svelte';
import { resetCore } from '../core.ts';
import AreaPage from '../../testdata/AreaPage.svelte';
import EnvPanel from '../../views/delivery/EnvPanel.svelte';
import { pages } from '../../views/arrives/index.ts';
import { loadAt } from '../../testdata/pages.ts';
// what each page's load takes from the address
const derive = (r: Route) => ({ goal: goalOf(r.query), step: stepOf(r.query), use: r.query.get('use') || '', unknown: r.query.get('goal') || '', id: r.seg[1] ?? '', path: r.seg.slice(1).join('/') });
import { route as resolve, type Route } from '../../router.ts';

const at = (hash: string) => { const r = resolve(hash); if (r.kind !== 'area') throw new Error(hash + ' is not ported'); return r.route as Route; };
const meta = { asOf: '2026-11-30T10:00:00Z', completeness: 'complete' };
const ENV = {
  environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [],
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'dev', to: 'prod', gates: [{ type: 'approval', rule: '1 approval', state: 'pass', stages: 1 }] }] }],
};

describe('the arrives-with routes (M10)', () => {
  beforeEach(() => { resetCore(); for (const f of Object.values(api)) f.mockReset(); document.body.innerHTML = ''; });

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

  it('plans an edited Code view as the YAML it shows, and refuses a line it cannot read at that line', async () => {
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetEntities.mockResolvedValue({ entities: [], count: 0, total: 0, meta });
    const m = (await loadAt(pages, at('#/build'))).map as NonNullable<PlatformMap>; const d = edFrom(m);
    expect(ladderChange(m, d, mapYaml(m, d).replace('- prod\n', '- staging\n'))).toEqual({ kind: 'ladder', name: 'platform-map', values: { environments: [{ name: 'dev' }, { name: 'prod' }], ladders: [{ name: 'web', path: ['dev', 'staging'], gates: { 'dev>prod': ['approval'] } }] } });
    expect(ladderChange(m, d, mapYaml(m, d) + 'oops\n')).toMatchObject({ code: 'ArgumentInvalid', message: expect.stringMatching(/line \d+: expected key: value, read oops/) });
  });

  it('splits the offerings repository into each declared offering\'s own', async () => {
    const kinds = ['application/vnd.pacto.block.offering.v1'];
    api.audit.mockImplementation(async (q: { object?: string[] }) => (q.object ? { events: [], total: q.object[0] === 'bucket' ? 3 : 2 } : { events: [{ object: 'queue' }, { object: 'postgresql' }, { object: 'bucket' }], total: 9 }));
    const out = await splitOfferings([{ k: 'contract', t: 'Contracts', kinds: ['c'], count: 1, q: '' }, { k: 'offering', t: 'Offerings', kinds, count: 9, q: 'closed parameters, fixed or tunable' }], ['postgresql', 'redis']);
    // postgresql is the one the catalog declares; bucket and queue stay in the offerings' own repository
    expect(out.map((r) => [r.t, r.count, r.obj ?? r.rest])).toEqual([['Contracts', 1, undefined], ['Offering postgresql', 2, 'postgresql'], ['Offerings', 7, ['postgresql']]]);
  });

  it('reads what each environment offers from the newest published platform map, and keeps it in the next document', async () => {
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetEntities.mockResolvedValue({ entities: [], count: 0, total: 0, meta });
    api.blockList.mockResolvedValue({ blocks: [{ kind: 'ladder', name: 'platform-map', ref: 'r', values: { environments: [{ name: 'prod', offerings: ['postgres'] }], ladders: [] } }], hidden: 0, pinned: false });
    const m = (await loadAt(pages, at('#/build'))).map as NonNullable<PlatformMap>;
    expect(m.avail).toEqual({ prod: ['postgres'] }); // dev is not listed: unknown, never none
    expect(mapDoc(m).environments).toEqual([{ name: 'dev' }, { name: 'prod', offerings: ['postgres'] }]);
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
    sessionStorage.clear();
    api.blockPlan.mockRejectedValue(Object.assign(new ApiError(422, 'ladder blocks arrive with the declarative platform update', 'KindNotPlanned')));
    const m = mapOf({ ...ENV, ...meta } as never);
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build?mode=code'), map: m, cat: null } });
    flushSync();
    const ta = document.body.querySelector<HTMLTextAreaElement>('#cv-src')!;
    ta.value = ta.value + '\n'; ta.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() => expect(document.body.textContent).toContain('KindNotPlanned'), { timeout: 3000 });
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'ladder', name: 'platform-map' }));
    // the typed YAML is the shared draft's own text: Build › Environments' Review and publish plans it
    expect(sessionStorage.getItem('pacto-ladder-code')).toBe(ta.value);
    unmount(app);
  });

  it('leaves publishing the map to the one Review and publish (#600 M15l)', () => {
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build'), map: mapOf({ ...ENV, ...meta } as never), cat: null } });
    flushSync();
    expect(document.body.querySelector('[data-cvpublish]')).toBeNull();
    expect(document.body.textContent).not.toContain('Publish the map');
    expect(document.body.querySelector<HTMLAnchorElement>('.cv-life [data-cvreview]')?.getAttribute('href')).toBe('#/build/environments?step=3');
    unmount(app);
  });

  it('reorders, adds and takes off a ladder step on the Build map as a draft, refusing a broken path at the field', () => {
    sessionStorage.clear();
    const m = mapOf({ ...ENV, environmentNames: ['dev', 'staging', 'prod'], ladders: [{ ...ENV.ladders[0], stations: ['dev', 'prod'] }, { ...ENV.ladders[0], id: 'data', name: 'data', services: 0, segments: [], stations: ['dev', 'staging'] }], ...meta } as never);
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build?focus=ladder:web'), map: m, cat: null } });
    flushSync();
    // the ladder panel (#600 M15i): the same one Build › Environments and Delivery draw
    const steps = () => [...document.body.querySelectorAll('.ladp .mt-steps > li > .t1')].map((x) => x.textContent);
    expect(steps()).toEqual(['dev', 'prod']);
    (document.body.querySelector('[aria-label="Move dev later"]') as HTMLButtonElement).click(); flushSync();
    expect(steps()).toEqual(['prod', 'dev']);
    const add = (v: string) => { const sel = document.body.querySelector<HTMLSelectElement>('[data-ld-add="web"]')!; sel.value = v; sel.dispatchEvent(new Event('change', { bubbles: true })); flushSync(); };
    add('staging');
    expect(steps()).toEqual(['prod', 'dev', 'staging']);
    add('dev');
    expect(document.body.querySelector('.ladp-def .ed-bad')?.textContent).toContain('LadderNotLinear');
    (document.body.querySelector('[aria-label="Remove staging from web"]') as HTMLButtonElement).click(); flushSync();
    expect(steps()).toEqual(['prod', 'dev']);
    expect(JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!).ladders[0].path).toEqual(['prod', 'dev']);
    unmount(app); sessionStorage.clear();
  });

  it('opens the inspector on a palette tile', () => {
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build'), map: mapOf({ ...ENV, ...meta } as never), cat: null } });
    flushSync();
    expect(document.body.querySelector('#cvs-h')?.textContent).toBe('Map summary');
    (document.body.querySelector('[data-gtile="approval"]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelector('#cvs-h')?.textContent).toContain('approval');
    expect(document.body.querySelector('#cvb')?.classList.contains('open')).toBe(true);
    unmount(app);
  });

  it('reads the registries, the installation, what Pacto found and who an advisory affects', async () => {
    api.audit.mockResolvedValue({ registries: [{ registry: 'ghcr.io/o', state: 'unknown', events: 0 }], facets: { kinds: [{ value: 'contract', count: 3 }] }, total: 3, hidden: 1, ...meta });
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, environments: [{ environment: 'prod', pointer: 'sha256:aa' }], ...meta });
    const reg = await loadAt(pages, at('#/build/registry'));
    expect(reg.registry).toMatchObject({ total: 3, hidden: 1, kinds: [{ value: 'contract', count: 3 }] });
    expect(reg.runs).toEqual({ by: { 'sha256:aa': ['prod'] }, partial: false });
    expect(reg.cur).toMatchObject({ k: 'contract', t: 'Contracts' });
    expect(api.audit).toHaveBeenLastCalledWith({ kind: ['contract'], limit: 6 });
    api.fleetOverview.mockResolvedValue({ summary: { services: 9, inferredServices: 4, goldenPaths: 2 }, meta });
    api.fleetProviders.mockRejectedValue(new Error('down'));
    api.fleetEntities.mockRejectedValue(new Error('down'));
    api.deliveryAdoptions.mockRejectedValue(new Error('down'));
    const w = await loadAt(pages, at('#/welcome'));
    expect(w.found).toEqual({ services: 9, inferred: 4, goldenPaths: 2, providers: [], ...meta });
    expect(w.breaks).toBeNull();
    expect(w.adopt).toBeNull();
    api.fleetAffected.mockResolvedValue({ query: 'CVE-1', items: [], summary: {} });
    resetCore(); // the environments read is shared by every page within a snapshot: new ladders are a new snapshot
    api.deliveryEnvironments.mockResolvedValue({ ladders: [{ segments: [{ from: 'test', to: 'prod', gates: [{ type: 'vuln', rule: 'No open vulnerability at or above critical in a signed scan no older than 168h', state: 'clear', stages: 1 }] }] }] });
    expect(await loadAt(pages, at('#/vulnerabilities/CVE-1'))).toMatchObject({ adv: { query: 'CVE-1', items: [], summary: {} }, gates: [{ into: 'prod', min: 'critical', age: '168h', rule: 'No open vulnerability at or above critical in a signed scan no older than 168h' }] });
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
    expect(setShow({}, valueAt('replicaCount', rc, undefined, host))).toBe('unknown');
    const decl = { kind: 'settings', name: 'pacto-settings', ref: 'r/pacto-settings:settings-2@sha256:b', signer: 'alice', values: { profile: 'platform', delivery: { breakGlass: { windowMinutes: 60 } } } };
    expect(versionOf(decl)).toBe('2');
    expect(valueAt('profile', fm.get('profile'), decl, host)).toMatchObject({ v: 'platform', src: 'declared' });
    expect(valueAt('scope', fm.get('scope'), decl, host)).toMatchObject({ src: 'chart default' });
    expect(setShow({ unit: 'min' }, valueAt('delivery.breakGlass.windowMinutes', undefined, decl, host))).toBe('60 min');
    expect(setShow({ labels: { cluster: 'Whole cluster' } }, { v: 'cluster', prov: '', src: '', tip: '' })).toBe('Whole cluster');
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

  it('opens Edit on an agent access row prefilled from the published document, which plans the same document again (M13c2)', async () => {
    sessionStorage.clear();
    const agents = [{ kind: 'agent-access', name: 'reviewers', ref: 'reg/pacto-agent-access:reviewers-1@sha256:cc', signer: 'oidc:alice', values: { identities: ['sa:agents:reviewer'], tools: ['pacto_block_list', 'pacto_block_plan'], namespaces: ['*'], environments: ['dev'] } }];
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings'), inst: null, audit: null, clusters: null, decl: { ...declOf(false), agents } } }); flushSync();
    document.body.querySelector<HTMLButtonElement>('[data-agedit="reviewers"]')!.click();
    expect(JSON.parse(sessionStorage.getItem('pacto-cf-agent')!)).toEqual({ name: 'reviewers', edit: 'reviewers', mode: 'propose', ids: 'sa:agents:reviewer', envs: ['dev'] });
    // the address names what is edited and where it returns (#600 M15l P8)
    expect(location.hash).toBe('#/build/new?goal=agent&step=1&edit=reviewers&back=%23%2Fsettings%3Fopen%3Dset-agents');
    // the row names the document, its level in the one pair of words, its tools and where it acts (P7, P9)
    const row = document.body.querySelector('#set-agents .src-i')!;
    expect(row.querySelector('b')!.textContent).toBe('reviewers');
    expect(row.querySelector('[data-aglevel]')!.textContent).toBe('Propose changes');
    expect(row.textContent).toContain('2 tools · acts in dev');
    unmount(app);
    document.body.innerHTML = '';
    api.blockPlan.mockResolvedValue({ kind: 'agent-access', name: 'reviewers', declarations: 'identities: []', intentDigest: 'sha256:a', changed: ['tools'], refusals: [] });
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=agent&step=4'), map: null, clusters: null } });
    await vi.waitFor(() => expect(document.body.querySelector('[data-cfchanged]')?.textContent).toBe('Changes tools'));
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'agent-access', name: 'reviewers', values: expect.objectContaining({ identities: ['sa:agents:reviewer'], environments: ['dev'] }) }));
    expect(document.body.textContent).toContain('Editing agent access reviewers');
    unmount(four);
    // the form asks only what the document carries: no expiry and no role it would never write (P7)
    const two = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=agent&step=2&edit=reviewers'), map: null, clusters: null } });
    flushSync();
    expect(document.body.querySelector('[data-cff="expDays"]')).toBeNull();
    expect(document.body.textContent).not.toMatch(/expires in|Role, read-only/);
    unmount(two);
  });

  it('draws Settings from the newest settings declaration: its version, its values, its history, read-only without settingsWrite', () => {
    location.hash = '#/settings';
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings'), inst: null, audit: null, clusters: ['hub'], decl: declOf(false) } }); flushSync();
    const b = document.body;
    expect(b.querySelector('.ph .n')!.textContent).toContain('version 2');
    expect(b.querySelectorAll('.set-g[data-sg]:not([data-sg="all"])')).toHaveLength(SETG.length);
    expect(b.querySelector('#set-qn')!.textContent).toMatch(new RegExp(`^${SETI.length} settings in ${SETG.length} groups, \\d+ more under Every chart value$`));
    expect(b.querySelector('[data-skey="replicaCount"] .set-ro')!.textContent).toBe('2');
    expect(b.querySelector('[data-skey="replicaCount"] .set-meta')!.textContent).toContain('declared');
    expect(b.querySelector('[data-skey="dashboard.mcp.enabled"] .set-meta')!.textContent).toContain('chart default');
    expect(b.querySelector('details[data-sg="profile"] select')).toBeNull();
    expect(b.querySelector('.set-ctx .callout.warn')!.textContent).toContain('local dashboard');
    const hist = b.querySelector('details[data-sg="history"]')!;
    expect(hist.querySelector('summary')!.textContent).toContain('version 2 is current · 2 versions');
    expect(hist.textContent).toContain('replicaCount: 1 → 2');
    expect(hist.querySelector('button')).toBeNull();
    const qi = b.querySelector<HTMLInputElement>('#set-q')!; qi.value = 'leader election'; qi.dispatchEvent(new Event('input')); flushSync();
    expect(b.querySelector('#set-qn')!.textContent).toBe('1 setting match');
    expect(b.querySelector<HTMLElement>('[data-skey="registry"]')!.hidden).toBe(true);
    qi.value = 'kernelEvidence.staleness'; qi.dispatchEvent(new Event('input')); flushSync();
    expect(b.querySelector('[data-skey="controller.kernelEvidence.staleness"]'), 'Every chart value answers the search').not.toBeNull();
    // one break-glass request flow: the service's Ops operation; Settings keeps the open grants and says where (P1)
    expect(b.querySelector('[data-bg-req]')).toBeNull();
    expect(b.querySelector('[data-bg-where] a')!.getAttribute('href')).toBe('#/services');
    expect(b.querySelector('#breakglass')!.textContent).toContain('Open grants');
    // Integrations turns Pacto's reads on and sends the connection itself to Data sources; no Backstage URL or token row (P2)
    expect(b.querySelector('details[data-sg="integrations"] .set-own a')!.getAttribute('href')).toBe('#/sources');
    expect(b.querySelector('[data-skey="dashboard.backstage.url"]')).toBeNull();
    (b.querySelector('input[value="oci"]') as HTMLInputElement).click(); flushSync();
    (b.querySelector('[data-xp-go]') as HTMLButtonElement).click(); flushSync();
    expect(b.querySelector('#xp-repo-e')!.textContent).toContain('ParameterRequired');
    expect(b.querySelector('#set-agents')!.textContent).toContain('No agent access is published');
    expect(b.querySelector('.selfm')!.textContent).toContain('version 2 is current');
    expect(b.querySelector('.selfm .xu-d > summary')?.textContent).toBe('Expose the dashboard');
    unmount(app);
    const code = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings?code=1'), inst: null, audit: null, clusters: null, decl: declOf(false) } }); flushSync();
    expect(b.querySelector('.fc-code pre')!.textContent).toContain('replicaCount: 2');
    unmount(code);
    const none = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings'), inst: null, audit: null, clusters: null, decl: { schema: SCHEMA, history: [], write: false, agents: null } } }); flushSync();
    expect(b.querySelector('.ph .n')!.textContent).toContain('no version published');
    expect(b.querySelector('[data-skey="replicaCount"] .set-ro')!.textContent).toBe('unknown');
    unmount(none); document.body.innerHTML = '';
  });

  it('edits a setting, previews the plan and publishes it as the next version when the caller may write settings', async () => {
    location.hash = '#/settings';
    api.blockPlan.mockResolvedValue({ kind: 'settings', changed: ['replicaCount'], intentDigest: 'sha256:i', declarations: 'replicaCount: 3\n' });
    api.blockPublish.mockResolvedValue({ ref: 'reg/pacto-settings:settings-3@sha256:c', draft: false });
    api.blockGet.mockResolvedValue({ inputSchema: SCHEMA });
    api.blockList.mockResolvedValue({ blocks: HIST, hidden: 0, pinned: false });
    api.capabilities.mockResolvedValue({ settingsWrite: true });
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/settings'), inst: null, audit: null, clusters: null, decl: declOf(true) } }); flushSync();
    const b = document.body;
    expect(b.querySelector('details[data-sg="profile"] select')).not.toBeNull();
    const n = b.querySelector<HTMLInputElement>('[data-skey="replicaCount"] input[type=number]')!;
    n.value = '3'; n.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
    expect(b.querySelector('#set-pend')!.textContent).toContain('replicaCount: 2 → 3');
    (b.querySelector('#set-pend .btn.primary') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(b.querySelector('#pv-h')).not.toBeNull());
    expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'settings', values: { profile: 'platform', scope: 'cluster', replicaCount: 3 } });
    [...b.querySelectorAll<HTMLButtonElement>('#set-pend button')].find((x) => x.textContent === 'Apply the change')!.click(); flushSync();
    [...b.querySelectorAll<HTMLButtonElement>('#set-pend button')].find((x) => x.textContent === 'Confirm and publish')!.click();
    await vi.waitFor(() => expect(b.querySelector('[role=status].callout')?.textContent).toContain('settings-3'));
    expect(api.blockPublish).toHaveBeenCalledWith({ kind: 'settings', values: { profile: 'platform', scope: 'cluster', replicaCount: 3 }, intentDigest: 'sha256:i' });
    expect(b.querySelector('#set-pend')).toBeNull();
    // Roll back to an earlier version: its whole document is the change; it opens the settings-rollback confirm, which
    // plans that version (installSettingsActs)
    expect([...b.querySelectorAll<HTMLButtonElement>('details[data-sg="history"] button')].find((x) => x.textContent === 'Roll back to version 1')!.dataset.act).toBe('settings-rollback:1');
    unmount(app); document.body.innerHTML = '';
  });

  it('keeps the create step between 1 and 4 and knows the goals', () => {
    expect(stepOf(new URLSearchParams('step=9'))).toBe(4);
    expect(stepOf(new URLSearchParams('step=x'))).toBe(1);
    expect(goalOf(new URLSearchParams('goal=offer'))?.[1]).toBe('Offer something to teams');
    expect(goalOf(new URLSearchParams('goal=nope'))).toBeUndefined();
  });

  it('draws each route with the arrives-with block naming its story, and API strings as text', () => {
    const draw = (hash: string, data: object = {}) => { const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at(hash), ...data } }); flushSync(); const h = document.body.innerHTML; unmount(app); document.body.innerHTML = ''; return h; };
    expect(draw('#/settings')).toContain('which gates judge vulnerabilities is unknown');
    expect(draw('#/settings', { gates: [{ into: 'prod', min: 'critical', age: '168h', rule: 'r' }] })).toContain('Into prod');
    expect(draw('#/vulnerabilities/CVE-1', { adv: { query: 'CVE-1', asOf: '', completeness: 'complete', items: [], total: 0, summary: { affected: 0, notAffected: 0, underInvestigation: 0, unknown: 2, notFound: 3 } } })).toContain('No signed SBOM carries CVE-1');
    expect(draw('#/repositories/github.com/o/r', { repo: null })).toContain('No repository github.com/o/r');
    const adv = { query: 'CVE-1', asOf: '2026-12-01T00:00:00Z', completeness: 'complete', total: 2, summary: { affected: 1, notAffected: 1, underInvestigation: 0, unknown: 0, notFound: 0, services: 1, owners: 1, consumers: 0 }, items: [
      { service: '<b>r</b>', serviceKey: 'service:r', revision: { key: 'r@1', version: '1.0.0' }, status: 'affected', severity: 'critical', fixedIn: '1.9.4', packages: [{ name: 'jsonkit', version: '1.9.1' }], runsIn: [{ target: 't', environment: 'prod' }], runsInTotal: 1, owner: 'pay', consumers: { items: [], total: 0 } },
      { service: 'l', serviceKey: 'service:l', revision: { key: 'l@1', version: '2.0.0' }, status: 'notAffected', packages: [{ name: 'jsonkit', version: '1.9.1' }], runsIn: [], runsInTotal: 0, consumers: { items: [], total: 0 } }] };
    const v = draw('#/vulnerabilities/CVE-1', { adv, gates: [{ into: 'prod', min: 'critical', age: '168h', rule: '' }] });
    expect(v).toContain('1 service affected, 1 in production; 1 not affected (VEX)');
    expect(v).toContain('VulnerabilityBlocksPromotion');
    expect(v).toContain('Plan the upgrade');
    expect(v).toContain('Notify 1 owner');
    expect(v).toContain('&lt;b&gt;r&lt;/b&gt;');
    expect(v).not.toContain('data-arrives');
    const repo = draw('#/repositories/github.com/o/r', { repo: { entity: { kind: 'repository', key: 'github.com/o/r', label: 'github.com/o/r' }, meta, repository: { facts: { caller: 'old', callerReason: '<b>x</b>', provenance: 'attested', plan: { state: 'blocked' }, services: [], servicesTotal: 1 }, services: [{ kind: 'service', key: 's', label: 'pay', status: 'NonCompliant' }], servicesTotal: 1, owners: [{ key: 'o', label: 'payments' }], publishes: [], publishesTotal: 0, runs: [], badges: [] } } });
    expect(repo).toContain('What does r publish, and for whom?');
    expect(repo).toContain('Move to trianalab/pacto@v5');
    // badges: who may show one is dashboard.badges, linked, never a toggle of the address (#600 M15l P11)
    expect(repo).not.toContain('Turn badges');
    expect(repo).toContain('href="#/settings?q=dashboard.badges"');
    expect(repo).not.toContain('shown in the README');
    // the CI step is one instruction shared with Home, and CI publisher trust is linked by its own name (P12)
    expect(repo).toContain(CI_STEP);
    expect(repo).toContain('href="#/sources/connect?kind=ci&amp;step=2"');
    expect(repo).toContain('&lt;b&gt;x&lt;/b&gt;');
    expect(repo).not.toContain('data-arrives');
    expect(draw('#/build/new?goal=gate&step=2')).not.toContain('data-arrives');
    const h = draw('#/build?list=1', { map: mapOf({ ...ENV, ladders: [{ ...ENV.ladders[0], name: '<img src=x>' }], ...meta } as never), cat: null });
    expect(h).toContain('&lt;img src=x&gt;');
    expect(h).not.toContain('<img src=x>');
    expect(h).toContain('Pacto could not read the catalog: its offerings are unknown, not none.');
  });

  // #600 M15l: the advisory page's security words and flows, one per finding of the product audit's security group
  it('says the VEX statement is a download, shows the exception on the revision and keeps one CLI line and one Audit log link', () => {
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
    expect(t).toContain('covered by an exception, expires 2026-12-20');
    // P10: one Open in Audit log on the page, the section's, which keeps every event about the services (exceptions too)
    const links = [...page.querySelectorAll('a')].filter((a) => a.textContent === 'Open in Audit log');
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['#/audit?obj=pay%2Cweb']);
    expect(page.querySelector('[id=v-act]')!.parentElement!.textContent).not.toContain('Open in Audit log');
    // P6: the revision drawer shows the exception and opens its drawer on that exception
    const fit = draw('#/vulnerabilities/CVE-1?focus=svc:pay', { adv, gates: null, aud });
    expect(fit.querySelector('[data-fitexc]')!.textContent).toContain('expires 2026-12-20, signed by ana@acme.io · not reachable');
    expect([...fit.querySelectorAll('[data-fitexc] a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['Change expiry', '#/vulnerabilities/CVE-1?do=exception&exc=update%3Apay'], ['Withdraw', '#/vulnerabilities/CVE-1?do=exception&exc=withdraw%3Apay']]);
    // P13: the exception drawer prints the form's one CLI line; P6: ?exc= opens the form on that exception; P5: expires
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

  it('groups the starter offerings, every one of them once, an unnamed one under Other (build-23)', () => {
    const all = cfStarters('offer');
    const g = starterGroups([...all, { ...all[0], id: 'brand-new' }]);
    expect(g.map((x) => x[1])).toEqual(['Network', 'Data', 'Security', 'Runtime', 'Operations', 'Other']);
    expect(g.flatMap((x) => x[2]).map((x) => x.id).sort()).toEqual([...all.map((x) => x.id), 'brand-new'].sort());
    expect(g.at(-1)![2].map((x) => x.id)).toEqual(['brand-new']);
  });

  it('lists the starter catalog Pacto ships in the Build palette and the create flow, as a catalog start', async () => {
    expect(STARTER.filter((x) => x.kind === 'offering').map((x) => x.name)).toEqual(expect.arrayContaining(['postgresql', 'certificate', 'cache', 'observability']));
    expect(STARTER.some((x) => x.kind === 'template')).toBe(true);
    expect(cfStarters('offer').find((x) => x.id === 'cache')).toMatchObject({ src: 'starter', start: { catalog: '' } });
    const decl = { ...CAT.offerings[0], n: 'postgresql', key: 'offering:postgresql', prov: 'declared' };
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build'), map: mapOf({ ...ENV, ...meta } as never), cat: { ...CAT, offerings: [...CAT.offerings, decl] } } });
    flushSync();
    const tiles = [...document.body.querySelectorAll('[data-cvadd^="st:"]')].map((b) => b.textContent);
    expect(tiles).toContain('certificate');
    expect(tiles).not.toContain('postgresql');
    (document.body.querySelector('[data-cvadd="st:cache"]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelector('#cv-ins a.btn')?.getAttribute('href')).toBe('#/build/new?goal=offer&step=1&use=cache');
    unmount(app);
    sessionStorage.clear();
    const cf = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1&use=cache'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect(document.body.querySelector('[data-cftab="starter"]')?.getAttribute('aria-selected')).toBe('true');
    expect(document.body.querySelector('#cf-ph')?.textContent).toContain('cache');
    // Your own (build-23): I have a chart reads where it lives and continues with the helm wrap it names
    (document.body.querySelector('[data-cftab="own"]') as HTMLButtonElement).click();
    flushSync();
    (document.body.querySelector('[data-cfownmode="have"]') as HTMLButtonElement).click();
    flushSync();
    const ref = document.body.querySelector('[data-cfownref]') as HTMLInputElement;
    ref.value = 'bitnami/redis'; ref.dispatchEvent(new Event('input')); flushSync();
    expect(document.body.querySelector('#cf-own-r')?.textContent).toContain('ProducerVersionMissing');
    ref.value = 'bitnami/redis:19.0.1'; ref.dispatchEvent(new Event('input')); flushSync();
    (document.body.querySelector('[data-cfuseown]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelector('#cf-ph')?.textContent).toContain('redis');
    unmount(cf);
    sessionStorage.clear();
    // Add to… (build-14): a declared offering lists the environments that do not have it, and one click drafts it there
    const dev = { ...decl, envs: ['dev'], envsPartial: false };
    const b = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build'), map: mapOf({ ...ENV, ...meta } as never), cat: { ...CAT, offerings: [dev] } } });
    flushSync();
    (document.body.querySelector('[data-cvadd="off:postgresql"]') as HTMLButtonElement).click();
    flushSync();
    const targets = [...document.body.querySelectorAll('.mp-addto [data-maddto]')] as HTMLButtonElement[];
    expect(targets.map((x) => x.textContent)).not.toContain('available in dev');
    expect(targets.length).toBeGreaterThan(0);
    const t = targets[0]; const env = t.textContent!.replace('available in ', '');
    t.click(); flushSync();
    expect(document.body.querySelector('.mp-addto + p[role="status"]')?.textContent).toContain(`postgresql is available in ${env} in this draft.`);
    expect(JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!).avail).toEqual({ [t.dataset.maddto!.slice(4)]: ['postgresql'] });
    unmount(b);
    sessionStorage.clear();
    // D-88.1 (build-30): a station whose environment a plan refusal names carries the ✕ refusal
    api.blockPlan.mockResolvedValue({ kind: 'ladder', refusals: [{ code: 'OfferingNotAccepted', message: 'x', path: 'spec.environments.prod.offerings[0]', cli: '' }] } as never);
    // a draft with changes is checked on its own (no publish here): the refusal marks the station it names
    { const m0 = mapOf({ ...ENV, ...meta } as never); sessionStorage.setItem('pacto-ladder-draft', JSON.stringify({ ...edFrom(m0), avail: { prod: ['postgresql'] } })); }
    const im = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build'), map: mapOf({ ...ENV, ...meta } as never), cat: CAT } });
    await vi.waitFor(() => expect(document.body.querySelector('[data-mst="prod"] .mt-rw')?.textContent).toContain('refusal'), { timeout: 3000 });
    expect(document.body.querySelector('[data-mst="dev"] .mt-rw')).toBeNull();
    unmount(im);
  });

  it('lists what Pacto found as the start the kernel plans, and parses running releases', () => {
    expect(cfFound('offer', CAT as never)).toMatchObject([{ id: 'xbucket', start: { inferred: 'ghcr.io/acme/xbucket@sha256:aa' }, params: ['class'] }]);
    expect(cfFound('golden-path', CAT as never)).toMatchObject([{ id: 'springboot', start: { inferred: 'default/springboot' } }]);
    expect(cfFound('offer', null)).toEqual([]);
    // a found offering says what it gives and where its producer found it (D-91)
    const x = { offerings: [{ ...(CAT as { offerings: object[] }).offerings.find((o) => (o as { n: string }).n === 'xbucket'), producer: 'crossplane-1', pub: 'crossplane', summary: 'S3 bucket' }], golden: [] };
    expect(cfFound('offer', x as never, { 'crossplane-1': 'production' })).toMatchObject([{ says: 'S3 bucket', tag: 'Crossplane · production' }]);
    // a plain Helm release or a labelled group that serves is found; a GitOps group, a batch job or a lone workload is only Not listed
    const rel = releasesOf([
      { label: 'redis-master', scope: 'cache-ns', secondary: 'StatefulSet', group: { rule: 'helm', namespace: 'cache-ns', name: 'redis', key: 'helm/cache-ns/redis' } },
      { label: 'reports-api', scope: 'reports', secondary: 'Deployment', group: { rule: 'instance', namespace: 'reports', name: 'reports-api', key: 'instance/reports/reports-api' } },
      { label: 'nightly-export', scope: 'shop', secondary: 'CronJob', group: { rule: 'helm', namespace: 'shop', name: 'exporter', key: 'helm/shop/exporter' } },
      { label: 'billing', scope: 'shop', secondary: 'Deployment', group: { rule: 'argocd', namespace: 'shop', name: 'shop', key: 'argocd/shop/shop' } },
      { label: 'k8s:x/shop/Deployment/lone', scope: 'shop', secondary: 'Deployment' },
    ], () => 'hub');
    expect(rel.map((r) => [r.name, r.kind, r.found])).toEqual([['redis', 'helm', true], ['reports-api', 'objects', true], ['exporter', 'helm', false], ['shop', 'objects', false], ['lone', 'objects', false]]);
    expect(cfFound('offer', CAT as never, {}, rel).slice(1).map((x) => [x.title, x.says, x.tag, x.start])).toEqual([
      ['redis', 'running · Helm release redis in cache-ns', 'running', { wrap: { kind: 'helm', name: 'redis', namespace: 'cache-ns' } }],
      ['reports-api', 'running · Kubernetes objects reports-api in reports', 'running', { wrap: { kind: 'objects', name: 'reports-api', namespace: 'reports' } }]]);
    expect(cfErrs(cfNew('offer')).map((e) => e.code)).toEqual(['ArgumentInvalid']);
    expect(cfErrs({ ...cfNew('offer'), pick: cfFound('offer', CAT as never)[0] }).map((e) => e.code)).toEqual(['NameInvalid']);
  });

  it('reads the catalog, the releases and the teams for a create goal the kernel plans', async () => {
    api.fleetEntities.mockImplementation(async (q: { kinds?: string[] }) => ({ entities: q.kinds?.[0] === 'service' ? [{ label: 'redis-master', key: 't', scope: 'shop', secondary: 'StatefulSet', group: { rule: 'helm', namespace: 'shop', name: 'redis', key: 'helm/shop/redis' } }] : q.kinds?.[0] === 'owner' ? [{ label: 'payments', key: 'o', services: 1 }, { label: 'team/payments', key: 'old' }] : [], count: 0, total: 0, meta }));
    api.audit.mockResolvedValue({ registries: [{ registry: 'ghcr.io/acme', state: 'read', events: 1 }], facets: { kinds: [] }, total: 1, hidden: 0, ...meta });
    api.fleetProviders.mockResolvedValue({ providers: [{ name: 'crossplane-1', cluster: 'production' }, { name: 'crossplane-2', cluster: 'hub' }], ...meta });
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    const p = await loadAt(pages, at('#/build/new?goal=offer&step=1'));
    expect(p.registry).toBe('ghcr.io/acme');
    expect(p.where).toEqual({ 'crossplane-1': 'production', 'crossplane-2': 'control plane' });
    expect(p.releases).toEqual([{ cluster: 'hub', ns: 'shop', name: 'redis', kind: 'helm', found: true }]);
    expect(p.teams).toEqual(['payments']);
    resetCore(); // a cluster joined: a new snapshot, so one shared clusters read answers again
    api.deliveryEnvironments.mockResolvedValue({ ...ENV, ...meta });
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [{ name: 'eu-prod', uid: 'e', state: 'approved' }, { name: 'ap-dev', uid: 'p', state: 'pending' }], ...meta });
    const g = await loadAt(pages, at('#/build/new?goal=gate&step=1'));
    expect(g.clusters).toEqual(['hub', 'eu-prod']);
    expect((g.map as NonNullable<PlatformMap>).ladders.map((l) => l.name)).toEqual(['web']);
  });

  // build-03..06, D-43.5..7: the environment, gate and agent goals walk the four steps and plan as their own
  // block kind; the kernel's answer is shown with its code, never a success it did not give

  it('walks a gate to Review and publish and plans it as a policy block', async () => {
    sessionStorage.clear();
    const map = mapOf({ ...ENV, ...meta } as never);
    api.blockPlan.mockRejectedValue(new ApiError(400, 'no planner is registered for kind policy; registered: offering', 'ArgumentInvalid'));
    const one = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=gate&step=1'), map, clusters: ['hub'] } });
    flushSync();
    expect(document.body.querySelector('#cf-h')?.textContent).toBe('Which promotions should this control?');
    expect((document.body.querySelector('[data-cff="seg"]') as HTMLInputElement).checked).toBe(true);
    unmount(one);
    document.body.innerHTML = '';
    // one gate per type on each step: the step already has an approval gate, so approvals are disabled and say why
    const h = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=gate&step=2'), map, clusters: ['hub'] } }); flushSync();
    const btn = document.body.querySelector('[data-cfaddrule="approval"]') as HTMLButtonElement;
    expect(btn.disabled).toBe(true); expect(btn.title).toMatch(/GateAlreadyOnStep$/);
    unmount(h); document.body.innerHTML = '';
    // on a step with no gate yet, approvals are a rule to add
    const bare = { ...map, ladders: map.ladders.map((l) => ({ ...l, gates: {} })) };
    const two = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=gate&step=2'), map: bare, clusters: ['hub'] } });
    flushSync();
    (document.body.querySelector('[data-cfaddrule="approval"]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelectorAll('.cf-rule').length).toBe(1);
    const who = document.body.querySelector<HTMLInputElement>('[aria-label="Who approves"]')!;
    who.value = 'team:payments'; who.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
    unmount(two);
    document.body.innerHTML = '';
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=gate&step=4'), map, clusters: ['hub'] } });
    await vi.waitFor(() => expect(document.body.querySelector('#cf-blk')?.textContent).toContain('ArgumentInvalid'));
    // one gate block per rule; its place on the step goes into the shared ladder draft once it publishes (#600 M15l)
    expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'policy', name: 'production-gate', values: { type: 'approval', approvers: ['team:payments'], count: 1 } });
    expect(api.blockPlan).not.toHaveBeenCalledWith(expect.objectContaining({ kind: 'ladder' }));
    expect((document.body.querySelector('[data-cfpublish]') as HTMLButtonElement).disabled).toBe(true);
    expect(document.body.textContent).not.toMatch(/arrives with/);
    unmount(four);
  });

  it('adds a vcluster environment to the shared draft with its environment offering, pinned by digest (M13c2, M15l)', async () => {
    sessionStorage.clear();
    const map = mapOf({ ...ENV, ...meta } as never);
    const off = 'r.io/offerings/vcluster@sha256:' + 'a'.repeat(64);
    sessionStorage.setItem('pacto-cf-environment', JSON.stringify({ where: 'vcluster', name: 'preview', envOff: 'r.io/offerings/vcluster:1.0.0' }));
    const one = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=environment&step=1'), map, clusters: ['hub'] } });
    flushSync();
    expect(document.body.querySelector('[data-cff="envOff"]')).not.toBeNull();
    unmount(one); document.body.innerHTML = '';
    // a tag is no digest: the draft waits for a pinned reference
    const bad = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=environment&step=4'), map, clusters: ['hub'] } });
    flushSync();
    expect((document.body.querySelector('[data-cfdraft]') as HTMLButtonElement).disabled).toBe(true);
    unmount(bad); document.body.innerHTML = '';
    sessionStorage.setItem('pacto-cf-environment', JSON.stringify({ where: 'vcluster', name: 'preview', envOff: off }));
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=environment&step=4'), map, clusters: ['hub'] } });
    flushSync();
    (document.body.querySelector('[data-cfdraft]') as HTMLButtonElement).click();
    const d = JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!);
    expect(d.envs.find((e: { name: string }) => e.name === 'preview')).toMatchObject({ off });
    expect(edPlacements(d, () => [])).toEqual([{ kind: 'placement', name: 'preview', values: { environment: 'preview', target: { offering: off } } }]);
    expect(location.hash).toBe('#/build/environments?step=3');
    expect(api.blockPublish).not.toHaveBeenCalled();
    unmount(four);
  });

  it('opens the one gate panel from Build: the step with its gates, Remove into the draft and the gate block\'s delete (#600 M15i, M15l)', async () => {
    sessionStorage.clear();
    const EB = { ...ENV, ladders: [{ ...ENV.ladders[0], segments: [{ from: 'dev', to: 'prod', gates: [{ type: 'person', rule: '1 approval', state: 'pass', stages: 1, block: 'two-approvers' }] }] }] };
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.deliveryEnvironments.mockResolvedValue({ ...EB, ...meta });
    api.blockList.mockResolvedValue({ blocks: [], hidden: 0, pinned: false });
    api.audit.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    const step = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build?focus=' + encodeURIComponent('env:prod/gate:web:dev>prod')), map: mapOf({ ...EB, ...meta } as never), cat: null } });
    flushSync();
    // the step card is the one step view: its gates in the vocabulary's words, Remove and + Add gate into the draft
    expect(document.body.querySelector('.mt-cgates [data-gopen="web|person"]')?.textContent).toContain('Approval');
    await vi.waitFor(() => expect(document.body.querySelector('[data-grm="web|person"]')).not.toBeNull());
    (document.body.querySelector('[data-grm="web|person"]') as HTMLButtonElement).click(); flushSync();
    expect(JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!).ladders[0].drop).toEqual({ 'dev>prod': ['person'] });
    expect(api.blockPublish).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(document.body.querySelector('[data-greview]')?.getAttribute('href')).toBe('#/build/environments?step=3'));
    unmount(step); document.body.innerHTML = ''; sessionStorage.clear();
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build?focus=gb:person'), map: mapOf({ ...EB, ...meta } as never), cat: null } });
    flushSync();
    expect(document.body.querySelector('.mt-card')?.textContent).toContain('on the way into prod in ladder web');
    await vi.waitFor(() => expect(document.body.querySelector('.mt-card [data-del="gateblock:person"]')).not.toBeNull());
    expect(document.body.querySelector('.mt-card [data-grm="web|person"]')?.textContent).toBe('Remove');
    unmount(app);
  });

  it('deleting an environment names the Stages it retires and removes where it ran once the ladders publish (M13c2)', async () => {
    sessionStorage.clear();
    const m = mapOf({ ...ENV, environmentNames: ['dev', 'qa', 'prod'], ladders: [ENV.ladders[0], { ...ENV.ladders[0], id: 'data', name: 'data', services: 0, stations: ['dev', 'qa'], segments: [{ from: 'dev', to: 'qa', gates: [{ type: 'check', rule: 'x', state: 'clear', stages: 3 }] }] }], ...meta } as never);
    const d0 = edFrom(m);
    sessionStorage.setItem('pacto-ladder-draft', JSON.stringify({ envs: d0.envs.filter((e) => e.id !== 'qa'), ladders: d0.ladders.filter((l) => l.id !== 'data') }));
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockPlan.mockImplementation(async (c: { kind: string; action?: string }) => (c.kind === 'placement' ? { kind: 'placement', intentDigest: 'sha256:p', refusals: [] } : { kind: 'ladder', declarations: 'ladders: []', intentDigest: 'sha256:l', refusals: [] }));
    api.blockPublish.mockResolvedValue({ ref: 'oci://r/x:1' });
    const off = 'reg.io/offerings/vcluster@sha256:' + 'a'.repeat(64);
    api.blockList.mockResolvedValue({ blocks: [{ kind: 'placement', name: 'qa', ref: 'r', values: { environment: 'qa', target: { offering: off } } }], hidden: 0, pinned: false });
    const three = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/environments?step=3'), map: m } });
    await vi.waitFor(() => expect(document.body.querySelector('[data-edgone="qa"]')?.textContent).toContain('Retires 3 Stages into qa'));
    await vi.waitFor(() => expect(document.body.querySelector('[data-edgone="qa"]')?.textContent).toContain('releasing the environment offering ' + off));
    expect(api.blockList).toHaveBeenCalledWith({ kind: 'placement' });
    expect(document.body.textContent).toContain('Delete environment qa');
    unmount(three);
    document.body.innerHTML = '';
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/environments?step=4'), map: m } });
    const pub = () => [...document.body.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent === 'Publish the platform map' && !b.disabled);
    await vi.waitFor(() => expect(pub()).toBeTruthy());
    pub()!.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain('Removed 1 placement: qa'));
    expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'placement', name: 'qa', action: 'delete' });
    expect(api.blockPublish.mock.calls.map((c) => c[0].kind)).toEqual(['ladder', 'placement']);
    unmount(four);
  });

  it('an environment on an environment offering names it from its placement and an edit plans the placement again (M13c2)', async () => {
    sessionStorage.clear();
    const m = mapOf({ ...ENV, ...meta } as never);
    const off = 'reg.io/offerings/vcluster@sha256:' + 'a'.repeat(64), next = 'reg.io/offerings/vcluster@sha256:' + 'b'.repeat(64);
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockList.mockResolvedValue({ blocks: [{ kind: 'placement', name: 'dev', ref: 'r', values: { environment: 'dev', target: { offering: off } } }], hidden: 0, pinned: false });
    api.blockPlan.mockImplementation(async (c: { kind: string }) => ({ kind: c.kind, declarations: 'x', intentDigest: 'sha256:p', refusals: [] }));
    api.audit.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    // Build › Environments lists it; its environment panel (#600 M15i) edits where it runs
    const page = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/environments'), map: m } });
    await vi.waitFor(() => expect(document.body.querySelector('[data-env-open="dev"]')?.closest('li')?.textContent).toContain('runs on an environment offering'));
    unmount(page);
    document.body.innerHTML = '';
    const app = mount(EnvPanel, { target: document.body, props: { id: 'dev', map: m, first: 'definition' } });
    const input = () => document.body.querySelector<HTMLInputElement>('[data-led-off="dev"]');
    await vi.waitFor(() => expect(input()?.value).toBe(off));
    expect(document.body.querySelector('[data-led-off="prod"]')).toBeNull();
    input()!.value = 'reg.io/offerings/vcluster:1';
    input()!.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    expect(document.body.textContent).toContain('BlockRefNotPinned');
    input()!.value = next;
    input()!.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    expect(JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!).envs[0].off).toBe(next);
    unmount(app);
    document.body.innerHTML = '';
    const plan = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/environments?step=3'), map: m } });
    await vi.waitFor(() => expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'placement', name: 'dev', values: { environment: 'dev', target: { offering: next } } }));
    expect(document.body.textContent).toContain('dev runs on the environment offering ' + next);
    unmount(plan);
  });

  it('edits a gate: plans its one gate block again, lists what changes and leaves the platform map (M13c2)', async () => {
    sessionStorage.clear();
    const map = mapOf({ ...ENV, ...meta } as never);
    api.blockPlan.mockResolvedValue({ kind: 'policy', name: 'readiness', declarations: 'type: readiness\nminScore: 90', intentDigest: 'sha256:g', changed: ['minScore'], refusals: [] });
    sessionStorage.setItem('pacto-cf-gate', JSON.stringify({ name: 'readiness', edit: 'readiness', seg: 'prod', segLad: 'web', rules: [{ t: 'readiness', min: 90 }] }));
    location.hash = '#/build/new?goal=gate&step=4&edit=readiness';
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=gate&step=4'), map, clusters: ['hub'] } });
    await vi.waitFor(() => expect((document.body.querySelector('[data-cfpublish]') as HTMLButtonElement).disabled).toBe(false));
    expect(api.blockPlan).toHaveBeenCalledTimes(1);
    expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'policy', name: 'readiness', values: { type: 'readiness', minScore: 90 } });
    expect(document.body.querySelector('[data-cfchanged]')?.textContent).toBe('Changes minScore');
    expect(document.body.textContent).toContain('Editing gate readiness');
    // a gate block holds one rule
    unmount(four);
    document.body.innerHTML = '';
    sessionStorage.setItem('pacto-cf-gate', JSON.stringify({ name: 'readiness', edit: 'readiness', seg: 'prod', segLad: 'web', rules: [{ t: 'readiness', min: 90 }, { t: 'impact' }] }));
    location.hash = '#/build/new?goal=gate&step=4&edit=readiness';
    const two = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=gate&step=4'), map, clusters: ['hub'] } });
    flushSync();
    expect(document.body.querySelector('#cf-blk')?.textContent).toContain('ParameterOutOfRange');
    (document.body.querySelector('[data-cfstopedit]') as HTMLButtonElement).click();
    flushSync();
    expect(JSON.parse(sessionStorage.getItem('pacto-cf-gate')!).edit).toBe('');
    unmount(two);
    // a new gate never opens as the stored edit: the address names no edit, so the flow starts empty (P8)
    sessionStorage.setItem('pacto-cf-gate', JSON.stringify({ name: 'readiness', edit: 'readiness', rules: [{ t: 'readiness', min: 90 }] }));
    location.hash = '#/build/new?goal=gate&step=1';
    const fresh = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=gate&step=1'), map, clusters: ['hub'] } });
    flushSync();
    expect(document.body.textContent).not.toContain('Editing gate');
    expect((document.body.querySelector('[data-cff="name"]') as HTMLInputElement).readOnly).toBe(false);
    unmount(fresh);
  });

  it('holds an environment at step 1 until it has a name and adds it to the shared draft with its limits and placement (M15l)', async () => {
    sessionStorage.clear();
    const map = mapOf({ ...ENV, ...meta } as never);
    const one = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=environment&step=1'), map: null, clusters: ['hub'] } });
    flushSync();
    (document.body.querySelector('[data-cfnext="1"]') as HTMLButtonElement).click();
    flushSync();
    expect(document.body.querySelector('#cf-e-name')?.textContent).toContain('NameInvalid');
    unmount(one);
    document.body.innerHTML = '';
    sessionStorage.setItem('pacto-cf-environment', JSON.stringify({ name: 'staging', joins: { web: 'dev' } }));
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=environment&step=4'), map, clusters: ['hub'] } });
    flushSync();
    (document.body.querySelector('[data-cfdraft]') as HTMLButtonElement).click();
    const d = JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!) as EdDraft;
    const e = d.envs.find((x) => x.name === 'staging')!;
    expect(e.place).toEqual([{ name: 'staging', cluster: 'hub', ns: 'staging' }]);
    expect(d.ladders[0].path).toEqual(['dev', e.id, 'prod']);
    const doc = mapDoc(edGraph(map, d), d) as { environments: { name: string; limits?: { defaultDeny?: boolean } }[] };
    expect(doc.environments.find((x) => x.name === 'staging')?.limits?.defaultDeny).toBe(true);
    expect(api.blockPlan).not.toHaveBeenCalled();
    unmount(four);
  });

  it('opens step 1 with the gate note when a later step has nothing picked', () => {
    sessionStorage.clear();
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=2'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect(document.body.querySelector('#cf-h')?.textContent).toBe('What do you want to offer?');
    expect(document.body.querySelector('.cf-gatenote')).toBeTruthy();
    expect([...document.body.querySelectorAll('.cf-rail h2')].map((h) => h.textContent)).toEqual(['Teams will see', 'One request creates', 'Available in', 'Checks']);
    unmount(app);
  });

  it('declares what Pacto inferred in the one Declare dialog, never the four steps (M15l services P3)', () => {
    for (const [goal, id, kind] of [['offer', 'xbucket', 'offering'], ['golden-path', 'springboot', 'golden path']]) {
      sessionStorage.clear(); ui.dialog = null;
      const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at(`#/build/new?goal=${goal}&step=1`), cat: CAT, releases: [], teams: ['payments'] } });
      flushSync();
      expect(document.body.querySelector(`[data-cfquick="found|${id}"]`), `${kind}: no publish beside the dialog`).toBeNull();
      (document.body.querySelector(`[data-cfpick="found|${id}"]`) as HTMLButtonElement).click();
      flushSync();
      expect(ui.dialog, kind).toMatchObject({ kind: 'custom', label: `Declare ${id}` });
      expect(document.body.querySelector('[data-cff="name"]'), `${kind}: nothing picked for the four steps`).toBeNull();
      unmount(app); document.body.innerHTML = ''; ui.dialog = null;
    }
  });

  it('plans the picked offering through POST /api/block/plan and publishes the plan you reviewed', async () => {
    sessionStorage.clear();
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
    sessionStorage.setItem('pacto-cf', JSON.stringify({ ...JSON.parse(sessionStorage.getItem('pacto-cf') || '{}'), owner: 'payments' }));
    const four = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=4'), cat: CAT, releases, teams: [] } });
    await vi.waitFor(() => expect((document.body.querySelector('[data-cfpublish]') as HTMLButtonElement).disabled).toBe(false));
    expect(api.blockPlan).toHaveBeenCalledWith({ kind: 'offering', name: 'xbucket', version: '0.1.0', owner: 'payments', start: { wrap: { kind: 'helm', name: 'xbucket', namespace: 'data' } } });
    (document.body.querySelector('[data-cfpublish]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(document.body.textContent).toContain('oci://reg/xbucket:0.1.0'));
    expect(api.blockPublish).toHaveBeenCalledWith(expect.objectContaining({ kind: 'offering', intentDigest: 'sha256:i' }));
    expect(document.body.querySelector('#cf-h')?.textContent).toContain('waits for a person to accept it');
    unmount(four);
  });

  it('shows the refusal a plan answers and keeps Publish off', async () => {
    sessionStorage.setItem('pacto-cf', JSON.stringify({ ...cfNew('offer'), name: 'xbucket', owner: 'payments', pick: cfFound('offer', CAT as never, {}, [{ cluster: 'hub', ns: 'data', name: 'xbucket', kind: 'helm', found: true }])[1] }));
    api.blockPlan.mockRejectedValue(new ApiError(422, 'xbucket 0.1.0 is not above the newest', 'VersionConflict'));
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=4'), cat: CAT, releases: [], teams: [] } });
    await vi.waitFor(() => expect(document.body.querySelector('#cf-blk')?.textContent).toContain('VersionConflict'));
    expect((document.body.querySelector('[data-cfpublish]') as HTMLButtonElement).disabled).toBe(true);
    unmount(app);
  });

  it('opens the one accept flow on the found tab with Declare open over an older pick, and refuses a name already declared (#600 M15l D1, D2, D14)', async () => {
    sessionStorage.setItem('pacto-cf', JSON.stringify({ ...cfNew('offer'), name: 'cache', pick: cfStarters('offer').find((x) => x.id === 'cache'), tab: 'starter' }));
    ui.dialog = null;
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1&use=xbucket'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    expect(document.body.querySelector('[data-cftab="found"]')?.getAttribute('aria-selected')).toBe('true');
    await vi.waitFor(() => expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Declare xbucket' }));
    ui.dialog = null;
    // one path to review: nothing publishes with defaults past the version and owner steps
    expect(document.body.querySelector('[data-cfquick]')).toBeNull();
    unmount(app);
    const d = { ...cfNew('golden-path'), name: 'springboot', pick: cfFound('golden-path', CAT as never)[0] };
    expect(cfErrs(d, false, true).map((e) => [e.step, e.code])).toEqual([[1, 'NameTaken']]);
    // a golden path published for the first time names its owner team too
    expect(cfErrs(d, true).map((e) => [e.step, e.code])).toEqual([[3, 'OwnerRequired']]);
  });

  it('gives the interface, adapter and catalog goals their one Import, and links starters to a remote catalog (#600 M15l D3, D13)', () => {
    sessionStorage.clear();
    const goal = (k: string) => goalOf(new URLSearchParams({ goal: k }))!;
    const a = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=adapter&step=1&iface=postgresql'), goal: goal('adapter'), step: 1, iface: 'postgresql' } });
    flushSync();
    expect(document.body.querySelector('#cf-h')?.textContent).toBe('Add an adapter');
    expect(document.body.querySelector('[data-icopen="adapter"]')).not.toBeNull();
    expect(document.body.querySelector('.cf-stepnav')).toBeNull();
    unmount(a); document.body.innerHTML = '';
    const c = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=catalog&step=1'), goal: goal('catalog'), step: 1 } });
    flushSync();
    expect(document.body.querySelector('[data-catopen]')).not.toBeNull();
    expect(document.body.querySelector('[data-cfstarters]')?.getAttribute('href')).toBe('#/build/new?goal=offer&step=1');
    unmount(c); document.body.innerHTML = '';
    const o = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/new?goal=offer&step=1'), cat: CAT, releases: [], teams: [] } });
    flushSync();
    (document.body.querySelector('[data-cftab="starter"]') as HTMLButtonElement).click(); flushSync();
    expect(document.body.querySelector('[data-cfremote]')?.getAttribute('href')).toBe('#/build/new?goal=catalog&step=1');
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

  it('suggests what Pacto found on the welcome page and previews who a breaking change would reach', () => {
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/welcome'), found: { services: 9, inferred: 4, goldenPaths: 2, providers: [], ...meta }, cat: CAT,
      breaks: { name: 'ledger', version: '2.1.0', next: '3.0.0', key: 'service:ledger', consumers: [{ name: 'billing', href: '#/services/billing' }], total: 1 } } });
    flushSync();
    expect([...document.body.querySelectorAll('.welcome-sug a.btn')].map((a) => a.textContent)).toEqual(['Use xbucket', 'Use Production gate', 'Use Propose changes agent access']);
    expect(document.body.querySelector('.welcome-sug a.btn')?.getAttribute('href')).toBe('#/build/new?goal=offer&step=1&use=xbucket');
    expect(document.body.textContent).toContain('ledger 3.0.0');
    (document.body.querySelector('[data-createm]') as HTMLButtonElement).click();
    flushSync();
    // every kind has its one entry in Create (#600 M15l D3): Create a service, the six goals, a ladder, interface, adapter, producer and catalog, and settings
    expect(document.body.querySelectorAll('.menu-pop [role=menuitem]').length).toBe(13);
    expect([...document.body.querySelectorAll('.menu-pop [role=menuitem]')].find((a) => a.textContent?.startsWith('Install a producer'))?.getAttribute('href')).toBe('#/sources?focus=src:crossplane&install=1');
    // the most common creation is in the menu people open first (M15l services P12): a service, from a golden path
    const svcItem = document.body.querySelector<HTMLAnchorElement>('.menu-pop [role=menuitem]')!;
    expect([svcItem.textContent?.trim().startsWith('Create a service'), svcItem.getAttribute('href')]).toEqual([true, '#/offerings?tab=golden-paths']);
    unmount(app);
  });
  it('reads where a chart lives into the helm wrap the kernel plans, and asks for a version (build-23)', () => {
    expect((cfChartPick('bitnami/redis:19.0.1') as { start: unknown }).start).toEqual({ wrap: { kind: 'helm', chart: 'redis', chartVersion: '19.0.1', repository: 'bitnami' } });
    expect((cfChartPick(' oci://ghcr.io/acme/producers/objectstore:v1.2.0 ') as { start: unknown }).start).toEqual({ wrap: { kind: 'helm', chart: 'objectstore', chartVersion: '1.2.0', repository: 'oci://ghcr.io/acme/producers' } });
    expect(cfChartPick('bitnami/redis')).toMatchObject({ code: 'ProducerVersionMissing' });
    expect(cfChartPick('bitnami/redis:latest')).toMatchObject({ code: 'ProducerVersionMissing' });
    expect(cfChartPick('redis')).toMatchObject({ code: 'OfferingWithoutProducer' });
  });
  it('takes a gate off a step in the draft, and names the gate block an edit plans (M13c2)', () => {
    const m = mapOf({ ...ENV, ...meta } as never);
    const g = edFrom(m); const onStep = () => edGraph(m, g).ladders[0].gates['dev>prod'].map((x) => x.type);
    expect(onStep()).toEqual(['approval']);
    expect(edDropGate(g, 'web', 'dev>prod', 'approval')).toBeNull();
    expect(onStep()).toEqual([]);
    expect(edDiff(m, g)).toEqual(['Remove gate approval from web: dev → prod']);
    expect((mapDoc(edGraph(m, g), g).ladders as { gates?: unknown }[])[0].gates).toBeUndefined();
    // putting it back undoes the drop rather than adding a second one
    expect(edAddGate(g, [], 'web', 'dev>prod', 'approval')).toBeNull();
    expect(edDiff(m, g)).toEqual([]);
    // the gate block a step's gate is, and the rule its edit starts from; a gate no block sets has none
    expect(gateEdit({ type: 'readiness', rule: 'Declared readiness at least 85 in production' })).toEqual({ name: 'readiness', rule: { t: 'readiness', min: 85 } });
    expect(gateEdit({ type: 'person', rule: 'A person approves', block: 'two-approvers' })).toEqual({ name: 'two-approvers', rule: { t: 'approval', n: 1, who: '' } });
    expect(gateEdit({ type: 'impact', rule: 'No consumer breaks' })?.rule.t).toBe('impact');
    for (const t of ['check', 'verify', 'soak', 'vuln', 'waves']) expect(gateEdit({ type: t, rule: '' })).toBeNull();
    // a progressive gate block: its waves, wait and budget from the rule the server writes
    expect(gateEdit({ type: 'waves', block: 'rollout', rule: 'Moves in 3 waves of 10%, 50%, 100%, waiting 10m between waves, holding while less than 20% of the error budget remains' }))
      .toEqual({ name: 'rollout', rule: { t: 'progressive', waves: '10,50,100', wait: '10m', budget: 20 } });
    expect(gateEdit({ type: 'waves', block: 'r', rule: 'Moves in 4 waves' })?.rule).toMatchObject({ waves: '25,50,75,100', wait: '', budget: null });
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
    const m = mapOf({ ...ENV, gateBlocksRead: true, ladders: [{ ...ENV.ladders[0], segments: [{ from: 'dev', to: 'prod', stages: 1, gates: [{ type: 'person', rule: 'A person approves', state: 'clear', stages: 1, block: 'two-approvers' }, { type: 'verify', rule: 'Verified', state: 'clear', stages: 1 }] }] }], ...meta } as never);
    expect((mapDoc(m).ladders as { gates?: Record<string, string[]> }[])[0].gates).toEqual({ 'dev>prod': ['two-approvers'] });
  });
  it('edits the ladders as a draft that refuses a broken path at the field and plans the rest', async () => {
    const m = mapOf({ ...ENV, environmentNames: ['dev', 'staging', 'prod'], ladders: [{ ...ENV.ladders[0], stations: ['dev', 'staging', 'prod'] }, { ...ENV.ladders[0], id: 'data', name: 'data', services: 0, stations: ['dev', 'prod'] }], ...meta } as never);
    const d = edFrom(m);
    expect(edTryPath(d, 'web', ['dev', 'prod', 'dev'])?.[0]).toBe('LadderNotLinear');
    expect(edTryPath(d, 'data', ['prod', 'dev'])?.[0]).toBe('LadderCycle');
    expect(edErrors(d, m)).toEqual([]);
    const x = { envs: [...d.envs, { id: 'new-1', name: 'Bad Name' }], ladders: [{ ...d.ladders[0], path: ['dev'] }, d.ladders[1]] };
    expect(edErrors(x, m).map((e) => e[0])).toEqual(['NameInvalid', 'ParameterOutOfRange']);
    expect(edDiff(m, x)).toEqual(['Add environment Bad Name', 'Ladder web: dev']);
    expect(edGraph(m, x).rungs.find((r) => r.id === 'prod')?.ups).toEqual(['dev']);
    // a new ladder's rule needs a value, one ladder takes everything else, and the rules are written as assignments
    const r = { envs: d.envs, ladders: [{ ...d.ladders[0], rule: { k: 'team' as const, v: '' } }, { ...d.ladders[1], rule: { k: 'domain' as const, v: 'data' } }] };
    expect(edErrors(r, m).map((e) => e[1])).toEqual(['One ladder takes "everything else".', 'A rule needs a value.']);
    r.ladders[0].rule = { k: 'default' as never, v: '' };
    expect(edErrors(r, m)).toEqual([]);
    expect(mapDoc(edGraph(m, r), r).assignments).toEqual([{ ladder: 'web', default: true }, { ladder: 'data', domain: 'data' }]);
    expect(edDiff(m, r)).toEqual(['web takes everything else', 'data takes domain = data']);
    // Add to… (build-14): an environment's whole offerings list once the draft adds one there, written under it
    const a = { ...d, avail: { prod: ['postgres', 'redis'] } };
    expect(mapDoc(edGraph(m, a), a).environments).toContainEqual({ name: 'prod', offerings: ['postgres', 'redis'] });
    expect(edDiff(m, a)).toEqual(['Offerings in prod: postgres, redis']);
    // Runs on (D-16.6): a label=value selector, matched against the clusters' labels, said in the diff
    const sel = { ...d, envs: d.envs.map((e) => (e.id === 'prod' ? { ...e, sel: 'region=eu' } : e)) };
    expect(edErrors(sel, m)).toEqual([]);
    expect(edDiff(m, sel)).toEqual(['prod runs on region=eu']);
    expect(edErrors({ ...d, envs: [{ id: 'prod', name: 'prod', sel: 'eu' }] }, m).map((e) => e[0])).toContain('ParameterOutOfRange');
    expect(selMatch('region=eu', ['a', 'b'], new Map([['a', { region: 'eu' }], ['b', { region: 'us' }]]))).toEqual(['a']);
    // a gate dragged onto a step (build: D-43): drawn on the step, written under the ladder, refused twice
    const g = edFrom(m); const onStep = (x: typeof g) => edGraph(m, x).ladders[0].gates['staging>prod'] ?? [];
    expect(edAddGate(g, onStep(g), 'web', 'staging>prod', 'soak')).toBeNull();
    expect(onStep(g).map((x) => x.type)).toContain('soak');
    expect((mapDoc(edGraph(m, g), g).ladders as { gates: Record<string, string[]> }[])[0].gates['staging>prod']).toContain('soak');
    expect(edDiff(m, g)).toEqual(['Gate soak on web: staging → prod']);
    expect(edAddGate(g, onStep(g), 'web', 'staging>prod', 'soak')?.[0]).toBe('GateAlreadyOnStep');
    expect(edDropGate(g, 'web', 'staging>prod', 'soak')).toBeNull();
    expect(edDiff(m, g)).toEqual([]);

    sessionStorage.clear();
    api.blockPlan.mockRejectedValue(new ApiError(400, 'no planner is registered for kind ladder', 'ArgumentInvalid'));
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockList.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    const app = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/environments'), map: m } });
    flushSync();
    expect(document.body.querySelector<HTMLSelectElement>('[data-ld-rk="web"]')?.value).toBe('');
    expect(document.body.querySelector('.ph .code-btn')?.getAttribute('aria-haspopup')).toBe('dialog');
    const web = () => document.body.querySelector('[data-edl="web"] .ed-path')!.textContent!.replace(/[^a-z ]/g, ' ').split(/\s+/).filter((w) => ['dev', 'staging', 'prod'].includes(w));
    (document.body.querySelector('[aria-label="Move dev later"]') as HTMLButtonElement).click();
    flushSync();
    expect(web()).toEqual(['staging', 'dev', 'prod']);
    (document.body.querySelector('[data-edl="web"] [data-ld-del="web"]') as HTMLButtonElement).click();
    flushSync();
    // Delete ladder on a ladder services follow is refused at its card with LadderInUse, and the ladder stays
    expect(document.body.querySelector('[data-edl="web"] .ed-bad')?.textContent).toContain('LadderInUse');
    expect(document.body.querySelector('[data-edl="web"]')).not.toBeNull();
    expect(document.body.querySelector('[data-edk="staging"] [data-env-open="staging"]')?.getAttribute('aria-haspopup')).toBe('dialog');
    expect(edDeleteEnv(JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!), 'staging')?.[0]).toBe('EnvironmentInUse');
    expect(JSON.parse(sessionStorage.getItem('pacto-ladder-draft')!).ladders[0].path).toEqual(['staging', 'dev', 'prod']);
    unmount(app);
    const plan = mount(AreaPage, { target: document.body, props: { pages, derive, route: at('#/build/environments?step=3'), map: m } });
    await vi.waitFor(() => expect(document.body.querySelector('.callout.err')?.textContent).toContain('ArgumentInvalid'));
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'ladder', name: 'platform-map' }));
    expect(document.body.textContent).toContain('Ladder web: staging → dev → prod');
    unmount(plan);
  });
});

describe('platform map words (#600 M15c)', () => {
  it('a step that names a published gate block opens the gate type the Stages draw it as', () => {
    expect(gateBlocksOf([{ name: 'rollout', values: { type: 'progressive' } }, { name: 'sec', values: { type: 'vulnerability' } }, { name: 'x' }])).toEqual({ rollout: 'waves', sec: 'vuln' });
  });
  it('names the default ladder a new service follows and the rules that assign another, unknown without a map', () => {
    const m = { rungs: [], ladders: [], gates: [], asOf: '', completeness: '', rules: { 'test-prod': { k: 'default' }, eu: { k: 'domain', v: 'payments' } } } as PlatformMap;
    expect(followsWords(m)).toBe('A new service follows ladder test-prod, unless a rule on the platform map assigns its team, domain or label another.');
    expect(followsWords(null)).toBeNull();
  });
});

describe('one environment editor (#600 M15i)', () => {
  const d0 = () => ({ envs: [{ id: 'dev', name: 'dev' }, { id: 'prod', name: 'prod' }, { id: 'lab', name: 'lab' }], ladders: [{ id: 'web', name: 'web', path: ['dev', 'prod'] }] });
  it('renames, places, retires and deletes an environment in the draft, refusing at the field', () => {
    const x = d0();
    expect(edRenameEnv(x, 'dev', 'Dev!')?.[0]).toBe('NameInvalid');
    expect(edRenameEnv(x, 'dev', 'prod')?.[0]).toBe('NameTaken');
    expect(edRenameEnv(x, 'dev', 'develop')).toBeNull();
    expect(x.envs[0].name).toBe('develop');
    expect(edRunsOn(x, 'lab', 'reg.io/offerings/vcluster:1')?.[0]).toBe('BlockRefNotPinned');
    expect(edRunsOn(x, 'lab', 'eu')?.[0]).toBe('ParameterOutOfRange');
    expect(edRunsOn(x, 'lab', 'region=eu')).toBeNull();
    expect(x.envs[2]).toEqual({ id: 'lab', name: 'lab', sel: 'region=eu', off: undefined });
    expect(edDeleteEnv(x, 'prod')?.[0]).toBe('EnvironmentInUse');
    edRetireEnv(x, 'prod');
    expect(x.ladders[0].path).toEqual(['dev']);
    expect(edDeleteEnv(x, 'prod')).toBeNull();
    expect(x.envs.map((e) => e.id)).toEqual(['dev', 'lab']);
    expect(edAddEnv(x)).toBe('new-1');
  });
  it('opens the definition first in Build and the live state first elsewhere, with the same fields', async () => {
    sessionStorage.clear();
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
      expect(document.body.querySelector('.envp-live')!.textContent).toContain('Changes here unknown');
      unmount(app);
      document.body.innerHTML = '';
    }
  });
});
