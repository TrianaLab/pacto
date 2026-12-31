// The entity pages (#600, phase M5): one truth per kind (the strip, the page header and the body read the same statusOf
// answer), no cluster uid or other key shown as a label, and the answer's asOf on the page.
import { describe, it, expect, afterEach, vi, onTestFinished } from 'vitest';
import { api } from '../../../lib/api.ts';
import { mount, unmount, flushSync } from 'svelte';
import { teamDomain, statusOf, withFindings, useTone, matchName, serviceModel, targetModel, ownerModel, contractModel, inferredModel, serviceCode, contributedModel, domainModel, toProblem, arrivesCode, entityCode, ownerCode, evidenceOf, winsOf, isSecretRef, loadPerson, targetParts } from './entity.ts';
import { gatewayNote } from '../../views/arrives/canvas.ts';
import ViewInferred from '../../views/entity/ViewInferred.svelte';
import Frame from '../../Frame.svelte';
import EntityPage from '../../views/entity/EntityPage.svelte';
import ViewContributed from '../../views/entity/ViewContributed.svelte';
import ViewExternal from '../../views/entity/ViewExternal.svelte';
import ViewPerson from '../../views/entity/ViewPerson.svelte';
import ViewDomain from '../../views/entity/ViewDomain.svelte';
import ViewCluster from '../../views/entity/ViewCluster.svelte';
import MemberActs from '../../views/ops/MemberActs.svelte';
import { ui, nav } from '../../ui.svelte.ts';
import ViewService from '../../views/entity/ViewService.svelte';
import ViewTarget from '../../views/entity/ViewTarget.svelte';
import ViewOwner from '../../views/entity/ViewOwner.svelte';
import ViewContract from '../../views/entity/ViewContract.svelte';
import { stampText } from '../../kit/kit.ts';
import { removeCommand } from '../../../lib/clusters.ts';
import { serveFacts, settle } from '../facts.testkit.ts';
import { memberDel } from '../../views/ops/ops.ts';
import { isoDlv } from './delivery.ts';
import { codeFor, workloadOf } from './entity.ts';
import { readDataBox } from './databox.ts';
import { readEnvironments } from './fleet.ts';
import { ask, forget } from '../core.ts';
import { fromWire } from '../fact.svelte.ts';

const UID = '5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11';
const AS_OF = '2026-11-30T15:18:18Z';
const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: AS_OF, completeness: 'partial' };
const parts = [
  { name: 'contract', state: 'ok', reason: 'the contract is valid' },
  { name: 'runtime', state: 'ok', reason: 'every operational target conforms to its contract' },
  { name: 'dependencies', state: 'unknown', reason: 'the fleet has no single version of postgresql to check against the range ^16.0.0' },
  { name: 'health', state: 'unknown', reason: 'Pacto cannot tell what its health check reports' },
  { name: 'readiness', state: 'warn', reason: 'readiness scores 70, below its minimum of 80' },
];
const es = { parts, worst: 4, reason: parts[4].reason };
const target = { kind: 'target', key: `${UID}/prod/Deployment/payments-service`, label: 'production / prod / payments-service', status: 'Compliant', scope: 'prod', parentService: 'payments-service' };
const svcDetail = {
  meta, status: 'Compliant', entityStatus: es,
  entity: { kind: 'service', key: 'payments-service', label: 'payments-service', status: 'Compliant', businessDomain: 'payments', declaration: 'declared' },
  service: {
    ownership: { owner: 'payments-team' }, currentRevision: { kind: 'revision', key: 'payments-service@sha256:acc9', label: 'payments-service 2.1.0', version: '2.1.0' },
    dependents: { total: 1, count: 1, items: [{ kind: 'service', key: 'api-gateway', label: 'api-gateway', status: 'Compliant' }] },
    relationships: { items: [{ relation: 'dependency', expected: true, observed: false, from: { kind: 'service', key: 'payments-service', label: 'payments-service' }, to: { kind: 'service', key: 'fraud-service', label: 'fraud-service', status: 'Compliant' }, declaredClaims: { items: [{ required: true, compatibility: '^1.0.0', rangeStatus: 'in-range' }] } }] },
    deployments: { total: 1, count: 1, items: [target] },
    contractCompleteness: { sections: [{ section: 'interfaces', state: 'declared' }, { section: 'summary', state: 'missing' }] },
    sources: { items: [{ kind: 'source', key: 'k8s-production', label: 'k8s-production', status: 'available' }] }, capabilities: { items: ['health'] },
  },
};
const code = arrivesCode('payments-service', 'pacto fleet get service:payments-service');
const text = (sel: string) => document.querySelector(sel)?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

describe('the entity data', () => {
  it("serviceCode: the contract, the Pacto resource the operator reconciles, then the Stages (codeFor)", async () => {
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async (kind) => (kind === 'service' ? svcDetail : { meta, entity: { kind: 'revision', key: 'payments-service@sha256:acc9' }, revision: { identity: { requestedRef: 'oci://demo.pacto.local/payments-service:2.1.0' } } }) as never);
    vi.spyOn(api, 'fleetRevisionDocument').mockResolvedValue({ revision: { label: 'payments-service 2.1.0' }, document: { path: 'pacto.yaml', content: 'service: {}' } } as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [] } as never);
    const c = (await serviceCode('payments-service', 'payments-service-code-test'))!;
    expect(c.files.map((f) => f.name)).toEqual(['pacto.yaml', 'service.yaml']);
    expect(c.files[1].text).toContain('kind: Pacto\nmetadata:\n  name: payments-service\n  namespace: prod\nspec:\n  contractRef:\n    oci: demo.pacto.local/payments-service:2.1.0\n  target:\n    workloadRef:\n      kind: Deployment\n      name: payments-service');
    vi.restoreAllMocks();
  });
  it('folds readiness into Contract valid and names the worst dimension, one answer for the whole page', () => {
    const s = statusOf(es as never)!;
    expect(s.dims.contract.s).toBe('warn');
    expect(s.dims.contract.r).toBe('readiness scores 70, below its minimum of 80');
    expect(s.wd).toBe('contract');
    expect(s.headline).toBe(s.dims.contract.r);
    // a dimension the server does not report is unknown, never fine
    expect(statusOf({ parts: [{ name: 'contract', state: 'ok', reason: 'valid' }] } as never)!.dims.health.s).toBe('unknown');
    // a contract with no readiness section passed its check: it is valid, never unknown (cold test 3, C3)
    expect(statusOf({ parts: [{ name: 'contract', state: 'ok', reason: 'the contract is valid' }, { name: 'readiness', state: 'unknown', code: 'MISSING_READINESS', reason: 'the contract declares no readiness' }] } as never)!.dims.contract)
      .toEqual({ s: 'ok', r: 'the contract is valid' });
  });
  it('a dependency error turns Dependencies red: a finding the page lists never reads Can\'t tell or fine on the strip', () => {
    const s = withFindings(statusOf(es as never), [{ dim: 'deps', sev: 'err', text: 'payments-service accepts postgresql ^16.0.0, which excludes 17.0.0', pk: 'range:payments-service' }])!;
    expect(s.dims.deps).toEqual({ s: 'err', r: 'payments-service accepts postgresql ^16.0.0, which excludes 17.0.0', pk: 'range:payments-service' });
    expect([s.wd, s.worst]).toEqual(['deps', 'err']);
    // a weaker finding never softens a worse dimension, and a finding of no dimension changes nothing
    expect(withFindings(s, [{ dim: 'deps', sev: 'warn', text: 'x', pk: 'p' }, { dim: 'owner', sev: 'err', text: 'y', pk: 'q' }])).toEqual(s);
    expect(withFindings(null, [])).toBeNull();
    // a lifecycle finding that names a provider is about the dependency
    const succ = { fixKey: 'checks:payments-service:lifecycle', service: 'payments-service', category: 'lifecycle', severity: 'error', code: 'SUCCESSOR_OUT_OF_RANGE', reason: 'payments-service accepts postgresql ^16.0.0, which excludes its successor 17.0.0', provider: { kind: 'service', key: 'postgresql', label: 'postgresql' }, entity: { kind: 'service', key: 'payments-service', label: 'payments-service' } };
    expect(toProblem(succ as never).dim).toBe('deps');
  });
  it('r5 C6: a dependency reads on Uses with the severity of the finding the strip reads, never a Problem beside warnings', () => {
    const ps = [{ dim: 'deps', sev: 'warn' as const, text: 'accept the payments-worker version that runs', pk: 'p', ref: { name: 'payments-worker' } }];
    const s = withFindings(statusOf(es as never), ps)!;
    expect(s.dims.deps.s).toBe('warn');
    expect(useTone(ps, 'payments-worker', 'out-of-range'), 'the finding decides, whatever the range reads').toEqual(['warn', 'Warning']);
    expect(useTone([{ ...ps[0], sev: 'err' }], 'payments-worker', 'in-range')).toEqual(['err', 'Problem']);
    expect(useTone([], 'payments-worker', 'out-of-range'), 'no finding: the range').toEqual(['err', 'Problem']);
    expect(useTone([], 'payments-worker', 'in-range')).toEqual(['ok', 'OK']);
    expect(useTone([{ ...ps[0], sev: 'unknown' }], 'payments-worker', 'unknown'), 'a finding that cannot tell is not a problem').toBeNull();
  });

  it('resolves a name in the address by label, by key or by an inferred workload key\'s last step', () => {
    const list = [{ kind: 'service', key: 'payments-service', label: 'payments-service' }, { kind: 'service', key: `k8s:${UID}%2Fshop%2FDeployment%2Flegacy-billing`, label: 'k8s:5b0c6c3e/shop/Deployment/legacy-billing' }, { kind: 'service', key: 'payments-service-v2', label: 'payments-service-v2' }];
    expect(matchName('payments-service', list as never).map((e) => e.key)).toEqual(['payments-service']);
    expect(matchName('legacy-billing', list as never)).toHaveLength(1);
    expect(matchName('missing', list as never)).toEqual([]);
  });

  it('reads the workload a found service runs from its key, as the builder\'s adopt door starts it (D3)', async () => {
    forget();
    const ents = vi.spyOn(api, 'fleetEntities').mockImplementation(async (q) => ({ entities: (q as { name: string }).name === 'legacy-billing' ? [{ kind: 'service', key: `k8s:${UID}%2Fshop%2FDeployment%2Flegacy-billing`, label: 'legacy-billing' }] : (q as { name: string }).name === 'payments-service' ? [{ kind: 'service', key: 'payments-service', label: 'payments-service' }] : [] }) as never);
    expect(await workloadOf('legacy-billing')).toBe('shop/Deployment/legacy-billing');
    expect(await workloadOf('payments-service'), 'a declared service names no workload').toBe('');
    expect(await workloadOf('nobody-adopt'), 'a name Pacto does not know').toBe('');
    ents.mockRestore(); forget();
  });

  it('turns an attention item into a problem row that keeps its source', () => {
    const p = toProblem({ fixKey: 'checks:orders-service:runtime', service: 'orders-service', severity: 'error', category: 'non-compliant', reason: 'the target has confirmed compliance drift against its contract', source: 'k8s-production' } as never, 'commerce-team');
    expect(p).toMatchObject({ sev: 'err', dim: 'runtime', src: 'k8s-production', text: 'orders-service the target has confirmed compliance drift against its contract' });
    // two targets reporting the same reason read apart
    expect(toProblem({ fixKey: 'checks:orders-service:runtime', service: 'orders-service', severity: 'error', category: 'non-compliant', reason: 'drifted', entity: { kind: 'target', key: 'k', label: 'production / prod / orders-service' } } as never).text).toBe('orders-service drifted (production / prod / orders-service)');
  });
});

// A page asks the same read once (e2e/stress.spec.ts): the service page and the builder it embeds read the newest
// published revision's pacto.yaml, and a data box's page and the service page read its Stages, through one cached read.
describe('one read per page', () => {
  afterEach(() => { vi.restoreAllMocks(); forget(); });
  it("the Code view and the builder's review base share the revision's pacto.yaml", async () => {
    const spy = vi.spyOn(api, 'fleetRevisionDocument').mockResolvedValue({ revision: { label: 'payments-service 2.1.0' }, document: { path: 'pacto.yaml', content: 'service: {}' } } as never);
    await Promise.all([codeFor('payments-service', 'payments-service@sha256:aa', 'cmd'), ask('fleetRevisionDocument', 'payments-service@sha256:aa', 'pacto.yaml')]);
    expect(spy).toHaveBeenCalledTimes(1);
  });
  it("a data box's page reads the service's Stages through the read every page shares", async () => {
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
    const spy = vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environments: [] } as never);
    await Promise.all([readDataBox('subscriptions', 'database'), readEnvironments({ service: 'subscriptions' })]);
    expect(spy).toHaveBeenCalledTimes(1);
  });
});

describe('the Code of a page with no declaration of its own', () => {
  it('a read-only entity exports what Pacto reads of it, titled by its kind', () => {
    const c = entityCode('domain', 'payments', 'pacto fleet get domain:payments', [['kind', 'Domain'], ['name', 'payments'], ['services', 2], ['teams', ['payments', 'a team']]]);
    expect([c.title, c.ref, c.files[0].name, c.files[0].kind]).toEqual(['domain payments', 'read-only fleet entity domain/payments', 'payments.yaml', 'fleet entity, read-only']);
    expect(c.files[0].text).toBe('kind: Domain\nname: payments\nservices: 2\nteams:\n  - payments\n  - "a team"');
    expect(entityCode('person', 'ana', '', [['teams', []]]).files[0].text).toBe('teams: []');
  });
  it("an owner exports its members and approvals as the owner policy reads them, with the text's SHA-256", async () => {
    const c = await ownerCode('payments', 'team:payments', { members: [{ identity: 'ana', role: 'dri', sources: ['contract-dri', 'owner-policy'], subject: 'ana', issuer: 'https://idp' }], approvals: ['ana may set the owner of any service'] } as never);
    expect(c.files[0].text).toBe('kind: OwnerPolicy\nteam: payments\nmembers:\n  - identity: ana\n    role: dri\n    issuer: https://idp\n    subject: ana\n    sources: [contract-dri, owner-policy]\napprovals:\n  - "ana may set the owner of any service"');
    expect(c.digest).toMatch(/^sha256:[0-9a-f]{64}$/);
  });
});

describe('the entity pages', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('service: the strip headline and the figure read the same status, no uid is a label, asOf is shown', async () => {
    const m = serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code);
    // the targets list is the served service.targets rows (RC12), dressed by the detail
    serveFacts({ 'service.targets': { total: 1, known: true, rows: m.targets.map((t) => t.key), unit: 'target' } });
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    await settle();
    expect(text('h1')).toBe('payments-service');
    // the verdict sentence is the header's; the strip under it carries the four dimensions only
    expect(text('.ph-verdict')).toContain(m.status!.headline);
    expect(document.querySelector('.headline')).toBeNull();
    expect(text('figure .fa, figure details p.fa')).toContain(m.status!.headline);
    expect(text('.plist .k a')).toBe('payments-service');
    expect(text('.plist')).toContain('Namespace prod on production');
    expect(document.body.textContent).not.toContain(UID);
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
    expect(document.querySelector('.ph .code-btn')).not.toBeNull();
  });

  it('service: Edit owner starts from the contact routes the current revision declares; none read is unknown, never none', () => {
    const rev = { entity: { kind: 'revision', key: 'rev' }, revision: { ownership: { contacts: { items: [{ type: 'email', value: 'pay@acme.io', purpose: 'support' }], truncated: false } } } };
    const m = serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code, rev as never);
    expect([m.contacts, m.contactsTruncated]).toEqual([[{ type: 'email', value: 'pay@acme.io', purpose: 'support' }], false]);
    // with no revision read, Edit owner sends no contact list, so it never drops the routes the contract declares
    expect(serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code).contactsTruncated).toBe(true);
  });

  // cold test 11 C14: a published version that runs is delivered, whatever revision key the newest one in use carries
  it('service: a published version is undelivered only while the version in use is another one', () => {
    const at = (pub: string, cur: string, pk = 'a', ck = 'b') => serviceModel({ ...svcDetail, service: { ...svcDetail.service, publishedRevision: { kind: 'revision', key: pk, label: '', version: pub }, currentRevision: { kind: 'revision', key: ck, label: '', version: cur } } } as never, undefined, { list: [], total: 0 }, code).undelivered;
    expect(at('1.0.0', '1.0.0')).toBe('');
    expect(at('1.1.0', '1.0.0')).toBe('1.1.0');
  });

  it('service: Where it runs groups by Stage and cluster, each target says what it runs; no second ladder line beside the scene', async () => {
    const run = { ...target, environment: 'production', running: { version: '2.1.0', match: 'exact', findings: 2, firstFinding: 'IMAGE_DIGEST_MISMATCH' } };
    const tag = { ...target, key: `${UID}/qa/Deployment/payments-service`, label: 'production / qa / payments-service', scope: 'qa', environment: 'qa', running: { version: '2.0.0', match: 'inferred', findings: 0 } };
    const d = { ...svcDetail, service: { ...svcDetail.service, deployments: { total: 2, count: 2, items: [run, tag] } } };
    const m = serviceModel(d as never, undefined, { list: [], total: 0 }, code, null, { claims: [], aud: { page: null, objs: [], label: '' }, wins: [], stages: ['production'] });
    serveFacts({ 'service.targets': { total: 2, known: true, rows: m.targets.map((t) => t.key), unit: 'target' },
      'service.placements': { total: 2, known: true, rows: [`production\t\tproduction\t${run.key}\t1\t0\t0\t0`, `qa\t\tproduction\t${tag.key}\t1\t0\t0\t0`], unit: 'place' } });
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    await settle();
    expect(text('#s-where .agg')).toContain('Stage production on cluster production');
    // qa is an environment no Stage delivers: it reads as an environment, never a Stage
    expect(text('#s-where .agg')).toContain('Environment qa on cluster production');
    expect(text('.plist')).toContain('2.1.0 · exact digest match');
    expect(text('.plist')).toContain('2 findings: IMAGE_DIGEST_MISMATCH');
    expect(text('.plist')).toContain('2.0.0 · matched by tag, not by digest');
    expect(text('.plist')).toContain('no finding');
    // #706 4.1: the ladder it follows is the lane of the shared scene, filtered to it (no second ladder line)
    expect(document.querySelector('.lad-line')).toBeNull();
  });

  const F = (total: number, unit: string, rows: string[] = []) => ({ total, known: true, rows, unit });
  it('service: its ladder sits near the top, each rung opens its Stage; every place it runs links to its Stage or target', async () => {
    // the page's counts are served (pkg/facts service.*): the environments its targets report and those that report none
    // where its targets run is served too (service.placements, service.environmentsObserved, RC12): every target, never the
    // detail's first page of them
    serveFacts({ 'service.environmentsObserved': F(2, 'observed environment', [`production\tCompliant\t${target.key}`, `qa\tNonCompliant\t${UID}/qa/Deployment/payments-service`]), 'service.targetsNoEnvironment': F(0, 'target reports no environment'), 'service.environments': F(2, 'environment', ['qa', 'production']),
      'service.targets': F(2, 'target', [`${UID}/qa/Deployment/payments-service`, target.key]),
      'service.placements': F(2, 'place', [`qa\t\tproduction\t${UID}/qa/Deployment/payments-service\t1\t1\t0\t0`, `production\t\tproduction\t${target.key}\t1\t0\t0\t0`]), 'service.clusters': F(1, 'cluster', ['production']) });
    const run = { ...target, environment: 'production', running: { version: '2.1.0', match: 'exact', findings: 0 } };
    const qa = { ...target, key: `${UID}/qa/Deployment/payments-service`, label: 'production / qa / payments-service', scope: 'qa', environment: 'qa', status: 'NonCompliant', running: { version: '2.0.0', match: 'exact', findings: 1 } };
    const d = { ...svcDetail, service: { ...svcDetail.service, deployments: { total: 2, count: 2, items: [qa, run] } } };
    const env = { environments: [{ service: 'payments-service', environment: 'production', cluster: 'production', namespace: 'prod', stage: 'payments', version: '2.1.0', held: 0 }], ladders: [] };
    const targets = serviceModel(d as never, undefined, { list: [], total: 0 }, code).targets;
    const m = serviceModel(d as never, undefined, { list: [], total: 0 }, code, null, { claims: [], aud: { page: null, objs: [], label: '' }, wins: [], stages: ['production'], dlv: isoDlv(env as never, 'payments-service', targets) });
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    // the ladder draws a page of the served service.environments (kit/FactList), once it is read
    await settle();
    const rung = document.querySelector<HTMLAnchorElement>('.svc-lad [data-rung="production"] a')!;
    expect(rung.getAttribute('href')).toBe('#/stages/payments-service/production');
    // #706 4.1: drawn on the shared path-to-production scene, filtered to the service
    expect(rung.closest('[data-svc-scene="payments-service"]')).not.toBeNull();
    expect(text('.svc-lad [data-rung="production"]')).toContain('v2.1.0 · compliant');
    // r5 M4: one control per environment card opens that environment (its Stage), never a second one beside it
    expect([...document.querySelectorAll('.svc-lad [data-rung="production"] :is(a, button)')].filter((x) => /production/.test(x.textContent ?? '') && !x.closest('.sub'))).toHaveLength(1);
    expect(document.querySelector('.svc-lad [data-rung-env]')).toBeNull();
    // Where it runs comes before the drawing and More details: near the top
    expect(document.querySelector('.svc-lad')!.compareDocumentPosition(document.querySelector('#svc-map')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(text('#s-lad')).toContain('Where it runs');
    const where = [...document.querySelectorAll<HTMLAnchorElement>('#s-where a.aggb:is([href^="#/targets"], [href^="#/stages"])')].map((a) => [a.textContent!.replace(/\s+/g, ' ').trim().split(' 1')[0], a.getAttribute('href')]);
    expect(where).toEqual([['Environment qa on cluster production', `#/targets/${UID}/qa/Deployment/payments-service`], ['Stage production on cluster production', '#/stages/payments-service/production']]);
    expect(document.querySelector('.plist a[href="#/stages/payments-service/production"]')).not.toBeNull();
    await settle();
    // Environments is one section: what it runs in, then what the contract declares
    expect(text('#s-envs summary')).toContain('where it runs and the environments its contract declares');
    expect([...document.querySelectorAll('#s-envs .chips a')].map((a) => a.getAttribute('href'))).toEqual(['#/stages/payments-service/production', `#/targets/${UID}/qa/Deployment/payments-service`]);
  });
  it('service: with no Stage read, the ladder comes from where it runs and says so', async () => {
    serveFacts({ 'service.environments': F(1, 'environment', ['production']) });
    const run = { ...target, environment: 'production', running: { version: '2.1.0', match: 'exact', findings: 0 } };
    const d = { ...svcDetail, service: { ...svcDetail.service, deployments: { total: 1, count: 1, items: [run] } } };
    const pre = serviceModel(d as never, undefined, { list: [], total: 0 }, code);
    const m = { ...pre, dlv: isoDlv({ environments: [], ladders: [] } as never, 'payments-service', pre.targets) };
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    await settle();
    expect(text('.svc-lad')).toContain('No Stage delivers payments-service, so these are the environments its targets report.');
    expect(document.querySelector('.svc-lad [data-rung="production"] a')!.getAttribute('href')).toBe(`#/targets/${UID}/prod/Deployment/payments-service`);
  });
  it('service: Where it runs says its order and its checks in words, never ladder jargon or bare symbols (cold test minor 6)', async () => {
    const { default: SvcLadder } = await import('../../views/entity/SvcLadder.svelte');
    const rows = [{ env: 'test', vers: ['1.8.0'], comp: 'Compliant', clusters: [], href: '' }, { env: 'prod', vers: ['1.7.0'], comp: 'Compliant', clusters: [], href: '', gate: { checks: [...'abcdefg'].map((g) => ({ gate: g, label: g, tri: 'OK', text: `${g}: OK` })), count: { platform: 6, services: 1, text: '7', said: '6 platform gates + 1 added by services' }, tone: 'ok' } }];
    const scenes = await import('../../iso/scenes.ts');
    const spy = vi.spyOn(scenes, 'ladderRows').mockReturnValue({ ladder: 'main', from: 'stages', why: '', rows } as never);
    // the count is the served service.environments of pay (pkg/facts: its Stages', else where its targets run)
    // and the step's gate results are served (pkg/facts step.*)
    serveFacts({ 'service.environments': { total: 2, known: true, rows: ['test', 'prod'], unit: 'environment' }, 'step.checks|||||pay/prod': F(7, 'gate'), 'step.checksPassing|||||pay/prod': F(7, 'gate'),
      'step.checksFailing': F(0, 'gate'), 'step.checksWaiting': F(0, 'gate'), 'step.checksUnknown': F(0, 'gate'), 'step.checksNotRun': F(0, 'gate'), 'step.checksNotHere': F(0, 'gate'), 'step.checksAccepted': F(0, 'gate') });
    // one figure, one place: the count is drawn on its home, the service's page (a Stage's page names the section only)
    location.hash = '#/services/pay';
    app = mount(SvcLadder, { target: document.body, props: { m: { name: 'pay' } as never, title: 'Where it runs' } });
    await settle();
    // plain words on the service page (cold test 2, M14): the order a version moves in, and how many checks pass
    // text diet (2026-12-29): the order is the heading's tooltip, never a second line of words
    expect(text('#s-lad')).toBe('Where it runs 2 environments');
    expect(document.querySelector('#s-lad')!.getAttribute('title')).toBe('In the order a new version moves through them');
    expect(text('.lad-gate')).toBe('✓ gates');
    expect(document.querySelector('.lad-gate')?.getAttribute('title'), 'how they fare is in the tooltip').toContain('7 gates pass');
    expect(document.querySelector('.lad-gate')!.getAttribute('title')).toBe('Gates before prod: 7 gates pass; 6 platform gates + 1 added by services. a: OK; b: OK; c: OK; d: OK; e: OK; f: OK; g: OK');
    spy.mockReturnValue({ ladder: '', from: 'targets', why: '', rows } as never);
    unmount(app); app = mount(SvcLadder, { target: document.body, props: { m: { name: 'pay' } as never, title: 'Where it runs' } });
    await settle();
    expect(text('#s-lad')).toBe('Where it runs 2 environments');
    expect(document.querySelector('#s-lad')!.getAttribute('title')).toBe('Pacto reads no order for them'); // text diet: on hover
    spy.mockRestore();
  });

  it('target: the header word is the compliance the body reads, the cluster by its name', async () => {
    serveFacts({ 'target.findings': F(1, 'finding'), 'target.findingKinds': F(1, 'kind', ['IMAGE_DIGEST_MISMATCH']) });
    const d = { meta, entityStatus: es, entity: target, target: { kind: 'Deployment', compliance: 'NonCompliant', scope: 'prod', cluster: { id: UID, name: 'production' }, linkState: 'exact', service: { kind: 'service', key: 'payments-service', label: 'payments-service' }, revision: { kind: 'revision', key: 'r', label: 'payments-service 2.1.0', version: '2.1.0' }, findings: { items: [{ severity: 'error', code: 'PORT_NOT_DECLARED', contractPath: 'interfaces[0].port', message: 'Port 9464 is open' }] }, observedRuntime: { items: [{ key: 'replicas', value: '6' }] }, labels: { items: [] }, evidenceAt: AS_OF } };
    app = mount(ViewTarget, { target: document.body, props: { m: targetModel(d as never) } });
    flushSync();
    expect(text('.ph .stw')).toBe('✕not compliant');
    // the not-compliant word is a problem mark for the service it runs (the drill opens its findings); no Code: a target declares nothing
    expect(document.querySelector('.ph [data-ent="svc:payments-service"] .g-err')).not.toBeNull();
    expect(document.querySelector('.ph .code-btn')).toBeNull();
    expect(text('#t-rt summary .more')).toBe('Deployment · 6 replicas');
    await settle();
    expect(text('#t-find summary .more'), 'the summary counts in words; the codes are in the rows').toBe('1 finding of 1 kind');
    expect(text('.ph .asof')).toContain('Deployment in production/prod');
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
  });

  it('owner: counts come from the same answer the cards draw, and nothing invents a member', async () => {
    // the served facts of team:payments-team, as GET /api/facts answers them over this answer's two services
    serveFacts({ 'services|team:payments-team||||': { total: 2, known: true, rows: ['fraud-service', 'payments-service'], unit: 'service' } });
    const d = { meta, entityStatus: { ...es, services: { ok: 0, warn: 1, err: 0, unknown: 1 } }, entity: { kind: 'owner', key: 'team:payments-team', label: 'payments-team' }, owner: { services: { total: 2, items: [{ kind: 'service', key: 'fraud-service', label: 'fraud-service', status: 'Warning', businessDomain: 'payments' }, { kind: 'service', key: 'payments-service', label: 'payments-service', status: 'Compliant', businessDomain: 'payments' }] } } };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, null, { list: [], total: 0 }) } });
    await settle();
    expect(text('.ph .asof')).toContain('2 services · payments');
    expect(document.querySelectorAll('.scard')).toHaveLength(2);
    expect(text('.teamcard')).toContain('membership is unknown');
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
    const repos = () => [...document.querySelectorAll('details')].find((x) => x.querySelector('summary')?.textContent?.startsWith('Repositories'));
    // one figure, one place (2026-12-29): a fold names what it holds; its count is its list's
    expect(repos()?.querySelector('summary')?.textContent).toBe('Repositoriesthat publish its contracts');
    unmount(app!);
    // the team's repositories are the served repositories.inScope of its scope (pkg/facts: the repositories its services build from)
    serveFacts({ 'services|team:payments-team||||': { total: 2, known: true, rows: ['fraud-service', 'payments-service'], unit: 'service' }, 'repositories.inScope|team:payments-team||||': { total: 2, known: true, rows: ['github.com/acme/fraud', 'github.com/acme/payments'], unit: 'repository' } });
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, null, { list: [], total: 0 }) } });
    await settle();
    expect(repos()?.querySelector('summary')?.textContent).toBe('Repositoriesthat publish its contracts'); // one figure, one place: its list counts them
    expect([...repos()!.querySelectorAll('a.chipl')].map((a) => a.getAttribute('href'))).toEqual(['#/repositories/github.com/acme/fraud', '#/repositories/github.com/acme/payments']);
  });

  it('owner: the team page is members, one contact line and one to-do count; the rest sits under More details (#600 M16 phase 11)', async () => {
    // the members listed are the served team.members rows (RC12); the team read dresses each
    serveFacts({ 'team.members': { total: 2, known: true, rows: ['james.wilson', 'a-very-long-member-name@example.com'], unit: 'member' } });
    const d = { meta, entityStatus: es, entity: { kind: 'owner', key: 'team:payments', label: 'payments' }, owner: { services: { total: 0, items: [] } } };
    const team = { members: [{ identity: 'james.wilson', role: 'dri', sources: ['contract-dri'] }, { identity: 'a-very-long-member-name@example.com', role: 'member', sources: ['backstage'], email: 'a@example.com' }], contacts: [{ type: 'docs', value: 'https://docs' }, { type: 'chat', value: '#payments' }], approvals: [], hidden: { members: 0, services: 0 }, relations: { callers: [{ label: 'No identified owner', dependencies: 2 }, { label: 'Owner unknown', dependencies: 2 }, { owner: 'team:checkout', label: 'checkout', dependencies: 1 }], callees: [], offerings: [] }, pending: [] };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, team as never, { list: [], total: 0 }) } });
    flushSync();
    await settle();
    expect(text('.tc-contact')).toBe('Chat: #payments');
    expect(text('[data-role="dri"]')).toBe('directly responsible') // R4-23: the one role word set (identity.ts ROLE_SAID);
    expect(document.querySelector('.teamcard .provw, .teamcard .role')).toBeNull();
    expect(document.querySelector('#o-more')?.tagName).toBe('DETAILS');
    expect(document.querySelector('#o-needs')).toBeNull();
    // one unknown bucket: the two callers with no owner are one node
    expect([...document.querySelectorAll('#o-more .fn-l')].map((t) => t.textContent).filter((t) => /Owner unknown|No identified owner/.test(t ?? ''))).toEqual(['Owner unknown']);
  });

  it('contract: the version in the header is the revision the body and the Code view read', () => {
    const d = { meta, entityStatus: es, entity: { kind: 'revision', key: 'payments-service@sha256:acc9', label: 'payments-service 2.1.0' }, revision: { version: '2.1.0', current: true, valid: true, identity: { digest: 'sha256:acc9ec9460a6b15052380611d1d8560838731ae0db2830027a91ca74e460ee83' }, interfaces: { items: [{ name: 'http', type: 'openapi', ref: 'interfaces/openapi.json', visibility: 'internal', operationsKnown: true, operations: { total: 8 } }] }, dependencies: { items: [] }, contractCompleteness: { sections: [{ section: 'interfaces', state: 'declared' }] } } };
    const yaml = "pactoVersion: '2.0'\nservice:\n  name: payments-service\n  version: 2.1.0\n";
    const m = contractModel(d as never, 'payments-service', null, { ...code, files: [{ name: 'pacto.yaml', kind: 'contract', text: yaml }] });
    app = mount(ViewContract, { target: document.body, props: { m } });
    flushSync();
    expect(text('h1')).toBe('payments-service 2.1.0');
    expect(text('figure h2.fq')).toBe('What does this version offer, and what does it need?');
    expect(m.code.files[0].text).toBe(yaml); // the Code view shows the server's document byte for byte
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
  });

  it('contract: a ?dep= that names no dependency is said through the one notice (R9-34, RC52)', async () => {
    const { refusedParams, newRead } = await import('../urlParams.ts');
    newRead(true);
    location.hash = '#/services/payments-service/contract?dep=payments-ledger'; nav.hash = location.hash;
    const d = { meta, entityStatus: es, entity: { kind: 'revision', key: 'k', label: 'payments-service 2.1.0' }, revision: { version: '2.1.0', current: true, valid: true, identity: { digest: 'sha256:acc9' }, interfaces: { items: [] }, dependencies: { items: [] } } };
    app = mount(ViewContract, { target: document.body, props: { m: contractModel(d as never, 'payments-service', null, { ...code, files: [] }) } });
    flushSync();
    expect(refusedParams().map(([k]) => k)).toEqual(['dep']);
    location.hash = ''; nav.hash = '';
  });

  it('contract: accepted ranges and breaks count the signed records read; unread breaks say unknown, never 0', async () => {
    const base = { version: '2.1.0', current: true, valid: true, identity: { digest: 'sha256:acc9' }, interfaces: { items: [] }, dependencies: { items: [] } };
    const draw = (provenance: unknown) => {
      if (app) unmount(app);
      const m = contractModel({ meta, entityStatus: es, entity: { kind: 'revision', key: 'k', label: 'reports 2.1.0' }, revision: { ...base, provenance } } as never, 'reports', null, { ...code, files: [] });
      app = mount(ViewContract, { target: document.body, props: { m } });
      flushSync();
      return settle().then(() => text('#c-acc'));
    };
    const acc = { ranges: [{ record: 'r', state: 'counted', signer: 'ana@acme.com', fields: ['dependencies[ledger].compatibility'] }],
      breaks: [{ record: 'b', state: 'expired', signer: 'ana@acme.com', provider: 'ghcr.io/acme/ledger', version: '3.0.0', reason: 'expiry unknown' }], hiddenBreaks: 2 };
    // the counts are served (pkg/facts contract.accepted, .acceptedBreaks: unknown when no source read the records)
    serveFacts({ 'contract.accepted': F(1, 'range', ['dependencies[ledger].compatibility']), 'contract.acceptedBreaks': F(1, 'break', ['ghcr.io/acme/ledger@3.0.0']) });
    const read = await draw({ source: 'oci', bundle: { signature: { status: 'verified' }, referrers: { items: [] }, acceptances: acc } });
    // text diet: the fold's summary counts nothing; its list is the accepted records
    expect(read).toContain('Accepted breaks');
    expect(read).toContain('ledger 3.0.0');
    expect(read).toContain('2 more accepted breaks are hidden');
    serveFacts({ 'contract.accepted': F(0, 'range'), 'contract.acceptedBreaks': { total: 0, known: false, rows: [], unit: 'break' } });
    const unread = await draw({ source: 'oci', bundle: { signature: { status: 'verified' }, referrers: { items: [] } } });
    expect(unread).toContain('accepted breaks are unknown');
    expect(unread).not.toContain('Accepted breaks');
  });

  it('contract: the values matrix shows which file sets a key, never a secret\'s value; the Source fold is the server\'s document', async () => {
    serveFacts({ 'contract.fields': F(0, 'field'), 'contract.fieldsDeclared': F(0, 'field'), 'contract.fieldsAccepted': F(0, 'field'), 'contract.fieldsAttested': F(0, 'field'), 'contract.fieldsInferred': F(0, 'field'),
      'contract.keys': F(2, 'key', ['app.LOG_LEVEL', 'app.STRIPE_SECRET_KEY']), 'contract.environments': F(1, 'environment', ['staging']) });
    const rev = { version: '2.1.0', current: true, valid: true, identity: { digest: 'sha256:acc9' }, interfaces: { items: [] }, dependencies: { items: [] },
      configurations: { items: [{ name: 'app', required: true, values: { items: [{ key: 'LOG_LEVEL', value: 'info' }, { key: 'STRIPE_SECRET_KEY', value: '${STRIPE_SECRET_KEY}' }] } }] },
      environments: { total: 1, items: [{ name: 'staging', file: 'values-staging.yaml', lifetime: 'persistent', status: 'pass', findings: { total: 0 }, sets: [{ configuration: 'app', path: 'LOG_LEVEL' }] }] },
      provenance: { source: 'local' } };
    const yaml = 'service:\n  name: payments-service\n';
    const m = contractModel({ meta, entityStatus: es, entity: { kind: 'revision', key: 'k', label: 'payments-service 2.1.0' }, revision: rev } as never, 'payments-service', null, { ...code, files: [{ name: 'pacto.yaml', kind: 'contract', text: yaml }] });
    app = mount(ViewContract, { target: document.body, props: { m } });
    flushSync();
    await settle();
    const cells = [...document.querySelectorAll('.mtx tbody tr')].map((r) => r.textContent);
    expect(cells).toEqual(['LOG_LEVELF set', 'STRIPE_SECRET_KEY🔒 ref']);
    expect(document.querySelector('.mtx')!.textContent).not.toContain('${STRIPE_SECRET_KEY}');
    for (const b of ['‹ keys', 'keys ›', '‹ environments', 'environments ›']) expect([...document.querySelectorAll('#c-envs a.btn')].map((a) => a.textContent)).toContain(b);
    expect([...document.querySelectorAll('#c-src .srcv .ln')].map((l) => l.textContent)).toEqual(['1', '2']);
    // a revision read without its bundle: the signature and the referrers are unknown, never fine
    expect(text('#c-prov summary .more')).toBe('unknown · attached records unavailable · no SBOM');
    // with no provenance reported, the fields its pacto.yaml carries are declared there (it names no owner and no dependency)
    await settle();
    expect(text('#c-fields summary .more')).toBe('declared · accepted · attested · inferred');
  });

  it('service: the golden path it was created from reads by name and version, never [object Object]', () => {
    const d = { ...svcDetail, service: { ...(svcDetail as { service: object }).service, origin: { ref: 'oci://r/go-api', digest: 'sha256:ab', provenance: 'declared',
      goldenPath: { key: 'go-api', label: 'go-api', kind: 'service', href: '' }, revision: { key: 'go-api@sha256:ab', label: 'go-api@1.2.0', version: '1.2.0', kind: 'revision', href: '' } } } };
    const m = serviceModel(d as never, undefined, { list: [], total: 0 }, code);
    expect(m.origin).toEqual({ path: 'go-api', revision: '1.2.0', digest: 'sha256:ab' });
    expect(winsOf(null, { origin: m.origin })[0].t).toBe('Created from the golden path go-api 1.2.0');
  });

  it('service: a newer revision of its golden path is the newest version and the command that plans the upgrade (#600 M15c)', () => {
    const d = { ...svcDetail, service: { ...(svcDetail as { service: object }).service, origin: { ref: 'oci://r/go-api', digest: 'sha256:ab', provenance: 'declared',
      goldenPath: { key: 'go-api', label: 'go-api', kind: 'service', href: '' }, revision: { key: 'r', label: 'go-api@1.2.0', version: '1.2.0', kind: 'revision', href: '' }, behind: { version: '1.2.0', newest: '1.3.0', upgrade: 'pacto block plan --upgrade-origin 1.3.0' } } } };
    expect(serviceModel(d as never, undefined, { list: [], total: 0 }, code).origin?.behind).toEqual({ newest: '1.3.0', upgrade: 'pacto block plan --upgrade-origin 1.3.0' });
  });

  it('service: Where it runs shows each Stage\'s error budget as observed, an unread one Unknown with why, never a pass (D-82.4)', () => {
    const budgets = { read: 'partial', reason: 'namespace shop: forbidden', items: [
      { stage: 'shop/pay-prod', environment: 'production', completeness: 'complete', provenance: 'observed', remaining: -4, source: 'prometheus', asOf: '2026-12-07T09:00:00Z' },
      { stage: 'shop/pay-staging', environment: 'staging', completeness: 'unknown', provenance: 'observed', why: 'the query returned no series' },
    ] };
    const m = serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code, null, { claims: [], aud: { page: null, objs: [], label: '' }, wins: [], budgets: budgets as never });
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    const rows = [...document.querySelectorAll('.svc-budget li')].map((l) => l.textContent!.replace(/\s+/g, ' ').trim());
    expect(rows[0]).toContain('production✕overspent by 4%');
    expect(rows[1]).toContain('staging?Unknown');
    expect(rows[1]).toContain('the query returned no series');
    expect(text('#s-where')).toContain('partial: namespace shop: forbidden, so a missing Stage is unknown');
  });

  it('service: operations live on each Stage page, never on the service; an unread cost is Unknown, never 0', () => {
    const m = serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code);
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    expect(document.querySelector('.ops, [data-op]')).toBeNull();
    // no fleet list on a service route: its drawing carries no to do list of its own
    expect(document.querySelector('#me-queue')).toBeNull();
    // no revision read: the Environments fold stays out rather than claiming none
    expect(document.querySelector('#s-envs')).toBeNull();
    // the tabs are Overview | Changes | History | Cost, Overview current
    expect([...document.querySelectorAll('nav.tabs a')].map((a) => [a.textContent, a.getAttribute('href'), a.getAttribute('aria-current')])).toEqual([['Overview', '#/services/payments-service', 'page'], ['Changes', '#/services/payments-service/changes', null], ['History', '#/services/payments-service/history', null], ['Cost', '#/services/payments-service/cost', null]]);
    unmount(app); app = undefined; document.body.innerHTML = '';
    history.replaceState(null, '', '#/services/payments-service/cost');
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    // cost's one home is Metrics: the Cost tab links there with no amount
    expect(document.querySelector('.cost-sec a')?.getAttribute('href')).toBe('#/metrics?lens=cost&by=service');
    expect(text('.crumb')).toBe('Home›payments-service›Cost');
    history.replaceState(null, '', '#/');
  });

  it('service: the cost section links to the Cost lens in Metrics and draws no amount (one figure, one place)', () => {
    const m0 = serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code);
    const cost = { by: 'service', window: '30d', completeness: 'complete', managed: 'unknown', total: 1, meta: { asOf: '2026-12-01T10:00:00Z' }, sources: [{ id: 'opencost:eu-prod', status: 'available', currencies: ['EUR'] }],
      items: [{ key: 'service:registry.example/' + m0.name, amounts: [{ amount: 1716, currency: 'EUR' }] }] };
    history.replaceState(null, '', '#/services/payments-service/cost');
    app = mount(ViewService, { target: document.body, props: { m: { ...m0, cost: cost as never } } });
    flushSync();
    history.replaceState(null, '', '#/');
    expect(text('.cost-sec')).not.toContain('1,716');
    expect(document.querySelector('.cost-sec a')?.getAttribute('href')).toBe('#/metrics?lens=cost&by=service');
  });

  it('inferred: what a contract would say, the ranges nobody proposed kept unknown', async () => {
    const d = { meta, entity: { kind: 'service', key: `k8s:${UID}%2Fshop%2FDeployment%2Flegacy-billing`, label: 'k8s:5b0c6c3e/shop/Deployment/legacy-billing', declaration: 'inferred' }, service: { sources: { items: [{ key: 'cluster-detection', status: 'available' }] } } };
    const declare = { plan: { version: '0.1.0', ranges: [{ dependency: 'payments-service', compatibility: '', proposed: '^2.0.0', observed: '2.1.0' }, { dependency: 'ledger', compatibility: '', proposed: '' }], contract: { text: 'service: {}' } }, signing: { mode: 'none', reason: 'no login' }, write: { available: false }, drafts: [], draftsTotal: 0 };
    const m = inferredModel(d as never, 'legacy-billing', undefined, declare as never, code);
    // a range kept unknown comes first, so the figure's cap of seven never hides its mark
    expect(m.fields.map((f) => [f.path, f.accepted, f.source])).toEqual([['dependencies.ledger', false, 'no version observed'], ['dependencies.payments-service', true, 'observed 2.1.0']]);
    // what Pacto saw, by kind of evidence: the workload the cluster read and the catalog record that names its system
    const seen = inferredModel({ ...d, service: { ...d.service, workload: { kind: 'Deployment' }, inferredBusinessDomain: { source: 'backstage-catalog', value: 'billing', where: 'component:default/legacy-billing' }, ownership: { inferred: { source: 'acme-billing-codeowners', value: 'team:billing-ops', where: 'line 7 in acme/billing' } } } } as never, 'legacy-billing', { scope: 'shop' } as never, declare as never, code).seen;
    expect(seen).toEqual([{ label: 'Workload', sub: 'Deployment shop/legacy-billing', src: 'cluster-detection', how: 'observed' }, { label: 'CODEOWNERS', sub: 'line 7 in acme/billing', src: 'acme-billing-codeowners', how: 'inferred' }, { label: 'Backstage', sub: 'system billing', src: 'backstage-catalog', how: 'inferred' }]);
    // the calls seen, one node per source that saw them, a workload end by its name
    const edge = (from: string, to: string, count: number) => ({ from: { label: from, key: from }, to: { label: to, key: to }, observed: false, inferred: true, observationSources: { items: [{ source: 'k8s-production-mesh', count }] } });
    const im = inferredModel({ ...d, entity: { ...d.entity, key: 'k8s:uid/shop/Deployment/legacy-billing' }, service: { ...d.service, dependents: { total: 0 }, relationships: { items: [edge('k8s:uid/shop/Deployment/billing-worker', 'k8s:uid/shop/Deployment/legacy-billing', 42), edge('k8s:uid/shop/Deployment/legacy-billing', 'auth-service', 3)] } } } as never, 'legacy-billing', { scope: 'shop' } as never, declare as never, code, undefined, new Map([['k8s-production-mesh', 'Istio']]));
    const calls = im.seen;
    expect(calls.find((x) => x.src === 'k8s-production-mesh')).toEqual({ label: 'Istio', sub: 'billing-worker → legacy-billing and 1 more edge', src: 'k8s-production-mesh', how: 'inferred' });
    app = mount(ViewInferred, { target: document.body, props: { m } });
    flushSync();
    expect(text('h1')).toBe('legacy-billing');
    expect(document.body.textContent).not.toContain(UID);
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
    // an undeclared service has no Stage, so it offers no operation (flow audit B5); Restore and Back up live on a data box
    // audit r3 W17: nor an Operations card with nothing in it
    // the card shows while its Stage read is in flight, so wait for the read to settle rather than a fixed 50ms a loaded runner overruns
    await vi.waitFor(() => expect(document.querySelectorAll('.ops')).toHaveLength(0));
    // Found running is titled by its workload name and its one primary is Describe it in a contract (#600 M16 phase 7); a
    // range kept unknown is a problem mark that opens the gap; with no draft to review there is no Declare on the page (D3)
    const prim = document.querySelector<HTMLAnchorElement>('.ph-actions a.btn.primary')!;
    expect([prim.textContent, prim.getAttribute('href')]).toEqual(['Describe it in a contract', '#/build/service?adopt=shop%2FDeployment%2Flegacy-billing&name=legacy-billing&declare=1&from=service%3Alegacy-billing']);
    expect(document.querySelectorAll('[data-drill="gap:legacy-billing"]')).toHaveLength(1);
    expect(document.querySelector('[data-declare-fold]')).toBeNull();
  });

  it('contributed: who told Pacto, from the signed record, and nothing more', () => {
    const d = { meta, entity: { kind: 'service', key: 'registry.example%2Fstory%2Fpacto-inferred%2Facme-idp/ledger-sync', label: 'ledger-sync', declaration: 'inferred' }, service: { contribution: { producer: 'acme-idp', ref: 'registry.example/story/pacto-inferred/acme-idp/ledger-sync', repository: 'registry.example/story/pacto-inferred/acme-idp', keyId: 'acme-idp-2026' }, calls: { items: [{ kind: 'service', key: 'payments', label: 'payments' }] } } };
    app = mount(ViewContributed, { target: document.body, props: { m: contributedModel(d as never, 'ledger-sync', code) } });
    flushSync();
    expect(text('h1')).toBe('ledger-sync');
    expect(text('.ph .asof')).toContain('contributed by acme-idp');
    expect(text('figure h2.fq')).toBe('Who told Pacto about this service?');
    expect(text('.flow')).toContain('calls payments');
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
  });

  it('external: consumers as the server sees them, unclaimed when nobody owns it', () => {
    const m = { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [{ name: 'payments-service', prov: 'declared', state: 'ok' }], owner: { state: 'known', team: null }, vendor: null, sources: [], change: null, code };
    app = mount(ViewExternal, { target: document.body, props: { m: m as never } });
    flushSync();
    expect(text('h1')).toBe('Stripe');
    expect(text('.ph .tag.dash')).toBe('No owner');
    expect(text('figure .fa, figure details p.fa')).toContain('The services on the left call it. Nobody has claimed it');
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
  });
  it('external: U43 a contract owned by the vendor reads Run by its vendor, never Unclaimed, and claims nothing', () => {
    const m = { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [], owner: { state: 'known', team: null }, vendor: { owner: 'external/stripe', service: 'stripe-api' }, sources: [], change: null, code };
    app = mount(ViewExternal, { target: document.body, props: { m: m as never } });
    flushSync();
    expect(text('.ph [data-ext-vendor]')).toBe('Run by its vendor');
    expect(document.querySelector('.ph .tag.dash')).toBeNull();
    expect(text('figure .fa, figure details p.fa')).toContain('the contract of stripe-api is published under the vendor external/stripe');
  });
  // R7-15: a claimed vendor system keeps Run by its vendor (a claim never changes kind), and Take ownership is no green lead
  it('external: R7-15 a vendor system keeps Run by its vendor once a team owns it, and Take ownership never leads', () => {
    const vendor = { owner: 'external/stripe', service: 'stripe-api' };
    app = mount(ViewExternal, { target: document.body, props: { m: { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [], owner: { state: 'known', team: null }, vendor, sources: [], change: null, code } as never } });
    flushSync();
    expect(document.querySelector('[data-declare].primary'), 'Take ownership is not the page\'s green lead').toBeNull();
    unmount(app); document.body.innerHTML = '';
    app = mount(ViewExternal, { target: document.body, props: { m: { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [], owner: { state: 'known', team: 'payments' }, vendor, sources: [], change: null, code } as never } });
    flushSync();
    expect(text('.ph [data-ext-vendor]')).toBe('Run by its vendor');
  });
  // R15-06 (RC84): the vendor runs the system and is no owner: no line calls its team the owner
  it('external: R15-06 the vendor is never worded as an owner', () => {
    const vendor = { owner: 'external/stripe', service: 'stripe-api' };
    app = mount(ViewExternal, { target: document.body, props: { m: { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [], owner: { state: 'known', team: null }, vendor, sources: [], change: null, code } as never } });
    flushSync();
    const said = document.body.textContent ?? '';
    expect(said).toContain('published under the vendor external/stripe');
    expect(said).not.toMatch(/owned by external\/stripe|external\/stripe as its owner/);
  });
  // R15-06 (RC84): the page's owner is the object.owner fact, the one record every owner line and permission reads, never
  // a field of the detail beside it
  it('external: R15-06 the owner is the object.owner fact, never the detail\'s claim', async () => {
    serveFacts({ 'object.owner': { total: 1, known: true, rows: ['billing'], unit: 'team' } } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ meta, entity: { kind: 'external', key: 'stripe', label: 'Stripe' }, external: { external: { label: 'Stripe', claim: { owner: 'payments' } }, consumers: [] } } as never);
    vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: [] } as never);
    const { loadExternal } = await import('./entity.ts');
    const r = await loadExternal('stripe');
    expect((r as { model: { owner: unknown } }).model.owner).toEqual({ state: 'known', team: 'billing' });
  });
  // R18-12 (RC84): the system's one record names every object it is known by, and its Audit log reads them all: after Take
  // ownership the page's log said "0 events in all" while #/audit listed "Alice claimed stripe-api 2024.1.4"
  it('external: R18-12 a claim is an event of the system\'s own Audit log', async () => {
    serveFacts({ 'object.owner': { total: 1, known: true, rows: ['payments'], unit: 'team' } } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ meta, entity: { kind: 'external', key: 'stripe', label: 'Stripe' }, external: { external: { label: 'Stripe', claim: { service: 'stripe-api', owner: 'payments' } }, consumers: [] } } as never);
    vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: [] } as never);
    const ev = { object: 'stripe-api', subject: 'service/stripe-api', action: 'claimed', time: AS_OF, digest: 'sha256:c', registry: 'r', repository: 'stripe-api', actor: 'alice' };
    const audit = vi.spyOn(api, 'audit').mockImplementation((async (q: { object?: string[] }) => ({ events: (q.object ?? []).includes('stripe-api') ? [ev] : [], total: (q.object ?? []).includes('stripe-api') ? 1 : 0, registries: [] })) as never);
    const { loadExternal } = await import('./entity.ts');
    const r = (await loadExternal('stripe')) as { model: { objs: string[] } };
    expect(r.model.objs).toEqual(['stripe', 'stripe-api']);
    app = mount(ViewExternal, { target: document.body, props: { m: r.model as never } });
    await vi.waitFor(() => expect(audit.mock.calls.some(([q]) => ((q as { object?: string[] }).object ?? []).includes('stripe-api')), 'the page asks the log for the contract that claims it').toBe(true));
  });
  // survivor 5: an owner read Pacto cannot tell (or that failed) is unknown, never "no owner": the page offers no claim
  it('external: an unknown or failed owner read is unknown, never nobody', async () => {
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ meta, entity: { kind: 'external', key: 'stripe', label: 'Stripe' }, external: { external: { label: 'Stripe' }, consumers: [] } } as never);
    vi.spyOn(api, 'fleetAttention').mockResolvedValue({ items: [] } as never);
    const { loadExternal } = await import('./entity.ts');
    serveFacts({ 'object.owner': { total: 0, known: false, rows: [], unit: 'team' } } as never);
    expect(((await loadExternal('stripe')) as { model: { owner: unknown } }).model.owner).toEqual({ state: 'unknown' });
    serveFacts({ 'object.owner': { total: 0, known: true, rows: [], unit: 'team' } } as never);
    expect(((await loadExternal('stripe')) as { model: { owner: unknown } }).model.owner).toEqual({ state: 'known', team: null });
  });
  it('external: an unknown owner reads Owner unknown and offers no Take ownership', () => {
    const m = { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [], owner: { state: 'unknown' }, vendor: null, sources: [], change: null, code };
    app = mount(ViewExternal, { target: document.body, props: { m: m as never } });
    flushSync();
    expect(text('.ph [data-ext-owner-unknown]')).toBe('Owner unknown');
    expect(document.querySelector('[data-declare]'), 'no claim of what Pacto cannot tell the owner of').toBeNull();
    expect(text('figure .fa, figure details p.fa')).toContain('Pacto cannot tell who owns it');
    expect(document.body.textContent).not.toMatch(/No owner|Nobody has claimed/);
  });
  it('external: says Pacto cannot check it yet and offers no operation or retirement, owned or not', () => {
    const m = { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [{ name: 'payments-service', prov: 'declared', state: 'ok' }], owner: { state: 'known', team: 'payments' }, vendor: null, sources: [], change: null, code };
    app = mount(ViewExternal, { target: document.body, props: { m: m as never } });
    flushSync();
    expect(text('.ph-verdict')).toBe("Pacto can't check this yet: no contract validation, no runtime signal.");
    expect(document.body.textContent).not.toContain('every dimension checks out');
    expect(document.querySelector('.ops, [data-op], [data-del]')).toBeNull();
    expect([...document.querySelectorAll('button, a.btn, a.ovm-i')].map((b) => b.textContent!).filter((b) => /Retire|Deprecate|Restart|Roll back/.test(b))).toEqual([]);
  });

  it('person: teams and decisions only from the answer', () => {
    const ans = { meta, identity: 'james.wilson@example.com', teams: [{ owner: { kind: 'owner', key: 'team:payments-team', label: 'payments-team' }, label: 'payments-team', role: 'dri' }], teamsMore: 0, said: 'Member of payments-team.', decisions: [] };
    app = mount(ViewPerson, { target: document.body, props: { m: { kind: 'person', id: 'james.wilson', ans, code } as never } });
    flushSync();
    expect(text('h1')).toBe('james.wilson');
    expect(text('figure .fa, figure details p.fa')).toContain('Member of payments-team.');
    expect(document.querySelector('.cards')).toBeNull();
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
  });

  // R17-20 (RC38): a person page draws its teams with no team's problem mark, so loading it reads no problems
  it('person: loading a person reads no team problems', async () => {
    vi.spyOn(api, 'fleetPerson').mockResolvedValue({ meta, identity: 'ana', teams: [{ label: 'payments', ownerKey: 'team:payments', role: 'dri', provenance: 'declared', sources: [] }], decisions: [], total: 0 } as never);
    const att = vi.spyOn(api, 'fleetAttention');
    const r = (await loadPerson('ana-tone')) as { model: Record<string, unknown> };
    expect(att).not.toHaveBeenCalled();
    expect('probs' in r.model).toBe(false);
    vi.restoreAllMocks();
  });

  it('domain: the header error count is the server\'s, and the chips the services it names', async () => {
    // the served facts of domain payments: the header and the chips both read services.error's rows
    serveFacts({ 'services.error||payments|||': { total: 1, known: true, rows: ['orders-service'], unit: 'service' }, 'services.warning||payments|||': { total: 0, known: true, rows: [], unit: 'service' }, 'services||payments|||': { total: 2, known: true, rows: ['orders-service', 'billing'], unit: 'service' } });
    const d = { meta, entityStatus: es, entity: { kind: 'domain', key: 'domain:payments', label: 'payments' }, domain: { services: { total: 2, items: [{ kind: 'service', key: 'orders-service', label: 'orders-service', status: 'NonCompliant' }, { kind: 'service', key: 'payments-service', label: 'payments-service', status: 'Compliant' }] }, owners: { items: [] } } };
    app = mount(ViewDomain, { target: document.body, props: { m: domainModel(d as never) } });
    await settle();
    expect(text('.ph .asof')).toContain('2 services · ✕ 1');
    expect([...document.querySelectorAll('.folds .chipl')].map((a) => a.textContent)).toEqual(['✕orders-service']);
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
  });

  it('cluster: by its name, never its uid, and an unreachable member reads so', async () => {
    const m = { kind: 'cluster', name: 'eu-prod', uid: '9f1c4e2a-3b7d-4e19-a2c5-6d8f0b1e7a34', role: 'member', state: 'approved', status: 'unavailable', asOf: AS_OF, environments: ['production'], services: [{ name: 'payments-service', state: 'ok' }], meta: {}, code, aud: { page: { events: [{ time: '2026-11-02T10:00:00Z', registry: 'ghcr.io', repository: 'acme/payments', digest: 'sha256:bbbbbbbbbbbbbbbb', subject: 'sha256:0000', kind: 'application/vnd.pacto.decision.v1+json', action: 'promoted', actor: 'agent:claude', object: 'payments-service', verdict: 'verified' }, { time: '2026-11-01T10:00:00Z', registry: 'ghcr.io', repository: 'acme/payments', digest: 'sha256:aaaaaaaaaaaaaaaa', kind: 'application/vnd.pacto.bundle.v1+yaml', action: 'published', actor: 'repo:acme/payments', object: 'payments-service', tags: ['1.2.0'], version: '1.2.0', label: '1.2.0', verdict: 'verified' }], total: 132, hidden: 0, registries: [] }, objs: ['payments-service'], label: 'eu-prod' }, srcs: [{ id: 'targets-eu', kind: 'target-snapshot', status: 'available', lastSuccessfulSync: '' }] };
    app = mount(ViewCluster, { target: document.body, props: { m: m as never } });
    flushSync();
    expect(text('h1')).toBe('eu-prod');
    expect(text('.ph .st')).toContain('Unreachable');
    expect(text('.aud-mini h2')).toBe('Audit log');
    expect(document.body.textContent).not.toContain(UID);
    // the newest object's chain under its rows: each block opens its record; a referrer whose subject the filters hide is a ghost
    expect(text('.aud-mchain .ch-blk:not(.ch-ghost) b')).toBe('payments-service 1.2.0');
    expect(text('.aud-mchain .ch-ghost')).toContain('subject hidden by the filters');
    expect(text('.aud-mchain .ch-ghost')).toContain('it exists; clear a filter to see it');
    // #600 M15l: a block of the section's chain opens its zoom card, as a row does, never a search
    document.querySelector<HTMLElement>('.aud-mchain .ch-blk:not(.ch-ghost)')!.click();
    expect(location.hash).toMatch(/^#\/audit\?view=chain&focus=/);
    // the sources that report it, folded in from the Data sources cluster page
    expect(text('.fold summary')).toBe('Coverage by kind of evidenceevidence');
    expect(evidenceOf(['mesh', 'kubernetes-workloads', 'weird', 'traces', 'weird'])).toEqual(['workloads', 'edges', 'traces', 'weird']);
    expect(document.querySelector('.fold a[href="#/sources/targets-eu"]')).not.toBeNull();
    expect(text('.ph .asof-t')).toBe(stampText(AS_OF));
    // a member with no join read offers no person-signed decision
    expect(document.querySelector('[data-clact]')).toBeNull();
    unmount(app);
    // Re-approve and Remove from the fleet (M13c2, M15l): the one member lifecycle the Data sources zoom shows too. The hub
    // approves pending members only (#600 M15s), so a joined member offers no Re-approve (R11-16), only when it asks again
    // whether Re-approve applies to a joined member is the server's (person.may's na, pkg/facts Applies, TestApplies): the
    // unit run's person.may answers what the server answers for this object
    type Hook = (o: string, v: string, obj: string) => string | null | undefined;
    const G = globalThis as { __pactoTestMay?: Hook }, hook = G.__pactoTestMay!;
    G.__pactoTestMay = (o, v, obj) => { const r = hook(o, v, obj); return r && obj.split('|')[2] === 'fleetClusterApprove' && obj.split('|')[3] === 'joined' ? `${r}&na=${encodeURIComponent('The cluster is joined already, so there is nothing to approve.')}` : r; };
    onTestFinished(() => { G.__pactoTestMay = hook; });
    app = mount(ViewCluster, { target: document.body, props: { m: { ...m, join: { uid: 'aaaa0000', keyID: 'k1', repo: 'ghcr.io/acme/joins', canApprove: true } } as never } });
    flushSync();
    // R13-22 (RC63): the removal sits under the header's More (PageHeader dels), never beside the approve
    expect(document.querySelector('[data-clact="remove"]')).toBeNull();
    await vi.waitFor(() => expect(document.querySelector('.ph-more [data-del="cluster:eu-prod"]')?.textContent).toBe('Remove from the fleet'));
    expect(document.querySelector('[data-clact="approve"]')).toBeNull();
    expect(document.querySelector('[data-clnoapprove]')?.textContent).toContain('When its key rotates');
    unmount(app);
    // R11-16 (RC02): a pending member is approved in one place, its join tracker: the cluster page links there and offers no
    // Approve of its own
    app = mount(ViewCluster, { target: document.body, props: { m: { ...m, state: 'pending', join: { uid: 'aaaa0000', keyID: 'k1', repo: 'ghcr.io/acme/joins', canApprove: true } } as never } });
    flushSync();
    expect(document.querySelector('[data-clact="approve"]')).toBeNull();
    expect(document.querySelector('[data-cl-approve-at]')?.getAttribute('href')).toBe('#/sources/add-cluster?cl=eu-prod');
    unmount(app);
    app = mount(MemberActs, { target: document.body, props: { name: 'eu-prod', uid: 'aaaa0000', keyID: 'k1', repo: 'ghcr.io/acme/joins', pending: true, canApprove: true } });
    flushSync();
    document.querySelector<HTMLButtonElement>('[data-clact="approve"]')!.click();
    expect(ui.dialog).toMatchObject({ kind: 'custom', label: 'Approve eu-prod' });
    expect(removeCommand('aaaa0000', 'ghcr.io/acme/joins')).toBe('pacto cluster remove aaaa0000 --registry ghcr.io/acme/joins');
    ui.dialog = null;
    unmount(app);
    // #600 M15p: the cluster page reads canApprove, so a reader the hub's review does not allow sees Re-approve disabled
    // with why, never a refusal on submit; Remove from the fleet still opens, with pacto cluster remove as the second way
    app = mount(MemberActs, { target: document.body, props: { name: 'eu-prod', uid: 'aaaa0000', keyID: 'k1', repo: 'ghcr.io/acme/joins', pending: true, canApprove: false } });
    flushSync();
    const re = document.querySelector<HTMLButtonElement>('[data-clact="approve"]')!;
    expect(re.disabled).toBe(true);
    expect(document.getElementById(re.getAttribute('aria-describedby')!)?.textContent).toContain("hub's review does not let you approve");
    expect(memberDel('eu-prod', [], removeCommand('aaaa0000', 'ghcr.io/acme/joins')).cli).toBe('pacto cluster remove aaaa0000 --registry ghcr.io/acme/joins');
  });
});

// The frame stays on every entity page, filled from the answers or saying what is unknown: claims, what Pacto
// did, the Audit log, security, the delete menu, decisions waiting on a team, drafts and the compare.
describe('the frame on every entity page', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; history.replaceState(null, '', '#/'); });
  const heads = () => [...document.querySelectorAll('main h2, body h2')].map((h) => h.textContent!.replace(/\s+/g, ' ').trim());
  const btns = () => [...document.querySelectorAll('button, a.btn, a.ovm-i')].map((b) => b.getAttribute('aria-label') || b.textContent!.replace(/\s+/g, ' ').trim());
  const aud = (n: number, label: string) => ({ page: { events: Array.from({ length: Math.min(n, 5) }, (_, i) => ({ digest: 'sha256:' + i, kind: 'contract', registry: 'ghcr.io', repository: 'acme/' + label, time: AS_OF, verdict: 'verified', action: 'published', actor: 'ci', object: label, tags: ['1.0.' + i] })), total: n, hidden: 0, registries: [], facets: {}, buckets: [], completeness: 'complete' }, objs: [label], label });

  it('#706 4.1 rule 5: a template service its owner may edit draws one primary, Use this template, and Edit beside it as a plain button', async () => {
    const m = { ...serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code, null, { claims: [], aud: { page: null, objs: [], label: '' }, wins: [] }), template: true };
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    await settle();
    const prim = [...document.querySelectorAll('.ph-actions .btn.primary:not(dialog *)')];
    expect(prim.map((x) => x.textContent)).toEqual(['Use this template']);
    expect(document.querySelector('.ph-actions [data-svc-edit]')?.classList.contains('primary')).toBe(false);
  });

  it('service: claims with their phase, what Pacto did, security, the Audit log and one delete per claim', async () => {
    const targets = Array.from({ length: 30 }, (_, i) => ({ ...target, key: `${UID}/prod/Deployment/w${i}`, label: `production / prod / w${i}` }));
    const d = { ...svcDetail, service: { ...svcDetail.service, deployments: { total: 30, count: 30, items: targets } } };
    const run = { v: { name: 'payments-service', team: 'payments-team' }, pk: 'checks:payments-service:runtime', text: 'payments-service PROBE_MISSING', sev: 'warn', dim: 'runtime' };
    const m = serviceModel(d as never, undefined, { list: [run], total: 1 }, code, null, {
      claims: [{ offering: 'postgresql', provider: 'postgresql', phase: 'ready', tone: 'ok', word: 'OK', required: true, compatibility: '^16.0.0' }, { offering: 'objectstore', provider: 'minio', phase: 'unknown', tone: 'unknown', word: "Can't tell", required: true, compatibility: '' }],
      aud: aud(0, 'payments-service') as never, wins: [{ t: 'Requested postgresql, objectstore through offerings', s: 's', h: '#/offerings/postgresql' }],
      observed: { key: `${UID}/prod/Deployment/w0`, name: 'w0', tkind: 'Deployment', runtime: [{ key: 'replicas', value: '3' }], evidenceAt: AS_OF, source: 'k8s' } as never, stages: ['production', 'staging'],
    });
    // Uses and Is called by count the served service.uses and service.callers (pkg/facts)
    serveFacts({ 'findings.open': { total: 1, known: true, rows: ['service:payments-service X x'], unit: 'finding' }, 'service.uses': { total: 3, known: true, rows: ['postgresql', 'minio', 'fraud-service'], unit: 'dependency' }, 'service.callers': { total: 1, known: true, rows: ['checkout'], unit: 'caller' } , 'service.targets': { total: m.targets.length, known: true, rows: m.targets.map((t) => t.key), unit: 'target' } });
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    // Overview: To do beside the drawing, Uses (claims and dependencies in one list) and Is called by, then the rest under More details
    // Uses carries Add resource, and Data always shows (cold test 1, B4); Change opens the builder, where Preview lives
    // cold test 13 B6: Uses waits for the one read that sorts the blocks; Data sits above, in the one place every load draws it
    expect(document.querySelector('[data-svc-uses-reading]')?.textContent).toContain('Reading what payments-service uses…');
    await vi.waitFor(() => expect(document.querySelector('[data-svc-uses-reading]')).toBeNull());
    await settle();
    // #706 4.1: no To do card on the service page; its one next action is the header's primary
    expect(heads().slice(0, 4)).toEqual(['Data Add a data store', 'What is around it, and does every version fit?', 'Uses 3 Add a dependency', 'Is called by 1']);
    // r4 M18: the callers and the link to the drawing never sit side by side in one line
    expect(document.querySelector('.svc-by a[href="#svc-map"]')).toBeNull();
    expect(document.querySelector('[data-svc-seemap]')?.textContent).toBe('See them in the drawing');
    // r5 M4: Change switches this page into its edit mode: a button, like More and Code beside it
    expect(document.querySelector('[data-svc-change]')?.tagName).toBe('BUTTON');
    expect(document.querySelector('[data-svc-change]')?.getAttribute('data-href')).toBe('#/services/payments-service?edit=1');
    expect(document.querySelector('[data-svc-addres]')?.getAttribute('href')).toBe('#/services/payments-service?edit=1');
    expect(document.querySelector('[data-svc-data-add]')?.getAttribute('href')).toBe('#/services/payments-service?edit=1&find=database');
    expect(document.body.textContent, 'one Change at the top, no second entry point under the drawing').not.toContain('Edit what payments-service uses');
    expect(heads()).toEqual(expect.arrayContaining(['What Pacto did last 24 hours', 'All findings 1']));
    expect([...document.querySelectorAll('#svc-infra li')].map((l) => l.textContent), "Can't tell always says why (cold test 2, B1)").toEqual(['postgresql✓OKpostgresql · accepts ^16.0.0', "objectstore?Can't tellminio · its provider reports nothing on it yet", "fraud-service?Can't tellaccepts ^1.0.0 · Pacto reads no version of fraud-service to check the range against"]);
    // what runs, read from one target, and the Stage history of each environment it is delivered to
    expect(text('#s-rt summary .more')).toBe('no workload declared · Deployment observed');
    expect(text('#s-rt')).toContain('replicas3');
    expect([...document.querySelectorAll<HTMLAnchorElement>('#s-where a[href^="#/stages/"]')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['production Stage history: what ran when', '#/stages/payments-service/production'], ['staging', '#/stages/payments-service/staging']]);
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    const b = btns();
    // cold test 3 C10: one name for adding a resource (Add resource), and Try in a temporary environment beside Change
    expect(b).not.toContain('Request a resource');
    expect(document.querySelector('.ph-actions [data-svc-try]')?.textContent, '#706 4.1: the builder door names what it adds or changes').toBe('Add or change what it uses');
    expect(document.querySelectorAll('.ph-actions .btn.primary:not(dialog *)'), '#706 4.1 rule 5: one primary').toHaveLength(1);
    expect(document.querySelectorAll('.ph-actions .btn.primary').length, '#706 4.1: one primary in the header').toBeLessThanOrEqual(1);
    expect(document.querySelector('[data-next-step]'), '#706 4.1: no Next line restates it').toBeNull();
    expect(document.querySelector('[data-svc-edit]')?.textContent, 'the contract edit is Edit (glossary)').toBe('Edit');
    expect(document.querySelector('[data-svc-try]')?.tagName).toBe('BUTTON');
    expect(document.querySelector('[data-svc-try]')?.getAttribute('data-href')).toBe('#/services/payments-service?edit=1&try=1');
    for (const a of ['View file', 'Retire version 2.1.0', 'Deprecate service', 'Remove request postgresql', 'Remove request objectstore', 'Rescan in CI', 'Previous page', 'Next page']) expect(b).toContain(a);
    expect([...document.querySelectorAll<HTMLAnchorElement>('.pa a')].find((x) => x.textContent === 'Message owner')!.getAttribute('href')).toBe('#/teams/payments'); // R9-16 (RC38): every spelling of a team opens its one page
    // History: the Audit log about it
    unmount(app!); app = undefined; document.body.innerHTML = '';
    history.replaceState(null, '', '#/services/payments-service/history');
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    history.replaceState(null, '', '#/');
    expect(heads()).toContain('Audit log');
    expect(text('.aud-mini')).toContain('No event in the connected registries yet.');
  });

  it('service: with nothing on record, What Pacto did keeps its frame and says so; a failed Audit log read is unknown', async () => {
    const m = serviceModel(svcDetail as never, undefined, { list: [], total: 0 }, code, null, { claims: [], aud: { page: null, objs: ['payments-service'], label: 'payments-service' }, wins: [] });
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    expect(text('.wins')).toContain('Nothing Pacto did for payments-service in the last 24 hours is on record.');
    await vi.waitFor(() => expect(text('#svc-infra')).toContain("fraud-service?Can't tell"));
    unmount(app!); app = undefined; document.body.innerHTML = '';
    history.replaceState(null, '', '#/services/payments-service/history');
    app = mount(ViewService, { target: document.body, props: { m } });
    flushSync();
    history.replaceState(null, '', '#/');
    expect(text('.aud-mini')).toContain('so its events are unknown');
  });

  it('owner: a waiting change waits on the team in the Delivery fold, which opens each Stage; the Audit log counts its services\' events', async () => {
    // the Delivery fold counts and lists the served delivery.stages and todo.decide of the team (pkg/facts over the delivery read)
    serveFacts({ 'delivery.stages': { total: 1, known: true, rows: ['payments-service production (payments/payments-production)'], unit: 'Stage' }, 'todo.decide': { total: 2, known: true, rows: ['payments/a payments-service 2.2.0 staging', 'payments/b payments-service 2.2.0 prod'], unit: 'decision' } });
    const d = { meta, entityStatus: es, entity: { kind: 'owner', key: 'team:payments-team', label: 'payments-team' }, owner: { services: { total: 1, items: [{ kind: 'service', key: 'payments-service', label: 'payments-service', status: 'Compliant', businessDomain: 'payments' }] } } };
    const team = { members: [], contacts: [], approvals: [], hidden: { members: 0, services: 0 }, relations: { callers: [], callees: [], offerings: [] }, pending: [{ name: 'payments 2.2.0', namespace: 'payments', stage: 'staging', type: 'delivery.pacto.trianalab.io/trust', decision: 'approve' }, { name: 'payments 2.2.0', namespace: 'payments', stage: 'prod', type: 'delivery.pacto.trianalab.io/promote', decision: 'approve' }] };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, team as never, { list: [], total: 0 }, aud(1, 'payments-team') as never, [], [{ env: 'production' }]) } });
    await settle();
    // Delivery counts the team's Stages beside what is held, and opens each Stage
    expect([...document.querySelectorAll('.fold summary')].map((x) => x.textContent!.replace(/\s+/g, ' ').trim())).toContain('Deliveryits Stages and the decisions waiting on them'); // a fold names what it holds (one figure, one place)
    expect(document.querySelector('a[href="#/stages/payments-service/production"]')).not.toBeNull();
    expect(heads()).toContain('Audit log');
  });

  it("contract of an inferred service: says it has no contract yet and offers Describe it in a contract, never not found", () => {
    app = mount(EntityPage, { target: document.body, props: { noun: 'service', name: 'legacy-billing', model: { kind: 'nocontract', name: 'legacy-billing' } } });
    flushSync();
    expect(text('h1')).toBe('legacy-billing has no contract yet');
    expect(document.querySelector<HTMLAnchorElement>('.empty a.btn')!.getAttribute('href'), 'the one declare door, on its page (V15)').toBe('#/services/legacy-billing');
  });

  it('inferred: drafts open with Accept and Withdraw draft; Security says the SBOM is unknown and offers Describe it in a contract', async () => {
    // a hashchange an earlier test queued (a navigating click) fires here first, never after the Frame below opens a dialog
    await new Promise((r) => setTimeout(r));
    history.replaceState(null, '', '#/services/legacy-billing?drafts=1');
    const d = { meta, entity: { kind: 'service', key: 'k8s:x/shop/Deployment/legacy-billing', label: 'legacy-billing', declaration: 'inferred' }, service: { sources: { items: [] } } };
    const declare = { plan: { version: '0.1.0', intentDigest: 'i', ranges: [], contract: { text: 'service: {}' } }, signing: { mode: 'fresh-login' }, write: { available: true }, drafts: [{ tag: 'draft-3', digest: 'sha256:d', signed: true, state: 'open', asker: { subject: 'bob@acme.io' } }], draftsTotal: 1 };
    app = mount(ViewInferred, { target: document.body, props: { m: inferredModel(d as never, 'legacy-billing', undefined, declare as never, code, aud(0, 'legacy-billing') as never) } });
    flushSync();
    await vi.waitFor(() => expect(document.querySelector('[data-del]')).not.toBeNull()); // More loads its removals with the page
    const b = btns();
    for (const a of ['Accept', 'Edit', 'Describe it in a contract', 'Withdraw draft']) expect(b).toContain(a);
    // the declaration's entry is Build a service (D3): Declare this service opens only from a draft's Accept or Edit
    expect(document.querySelector('[data-declare-fold]')).toBeNull();
    expect(heads()).toContain('Audit log');
    unmount(app);
    // the one Declare dialog (M15l services P3): Edit marks the draft the new one supersedes; Declare plans with the
    // fields kept on the page, saves a draft where the host cannot sign, then withdraws the draft it supersedes
    const declared = vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ plan: declare.plan, signing: { mode: 'draft' }, write: { available: true } } as never);
    const accepted = vi.spyOn(api, 'fleetDeclareAccept').mockImplementation(async (body) => ((body as { mode: string }).mode === 'draft' ? { draft: true, tag: 'draft-4' } : {}) as never);
    const fr = document.createElement('div'), pg = document.createElement('div'); document.body.append(fr, pg);
    const frame = mount(Frame, { target: fr, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } });
    app = mount(ViewInferred, { target: pg, props: { m: inferredModel(d as never, 'legacy-billing', undefined, declare as never, code, aud(0, 'legacy-billing') as never) } });
    flushSync();
    expect(document.querySelector('[data-cf-publish]'), 'nothing signs or saves on the page itself').toBeNull();
    document.querySelector<HTMLButtonElement>('[data-draftedit="draft-3"]')!.click(); flushSync();
    expect(document.querySelector('[data-draftedit="draft-3"]')!.getAttribute('aria-pressed')).toBe('true');
    expect(document.body.textContent).toContain('Declare saves a new draft that supersedes draft-3');
    document.querySelector<HTMLButtonElement>('[data-declare="k8s:x/shop/Deployment/legacy-billing"]')!.click(); flushSync();
    await vi.waitFor(() => expect(document.querySelector('[role=dialog] [data-cf-publish]')).toBeTruthy());
    expect(declared).toHaveBeenCalledWith({ serviceKey: 'k8s:x/shop/Deployment/legacy-billing', accept: [], supersedes: { tag: 'draft-3', digest: 'sha256:d' } });
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')!.click();
    await vi.waitFor(() => expect(accepted).toHaveBeenCalledTimes(2));
    expect(accepted.mock.calls.map((c) => (c[0] as { mode: string }).mode)).toEqual(['draft', 'withdraw']);
    expect(accepted.mock.calls[1][0]).toMatchObject({ fromDraft: { tag: 'draft-3', digest: 'sha256:d' } });
    await vi.waitFor(() => expect(document.querySelector('[role=dialog] [data-cf-result]')!.textContent).toContain('It supersedes draft-3, now withdrawn.'));
    // Accept on a draft opens the same dialog, which plans that draft as it opens
    ui.dialog = null; flushSync();
    [...document.querySelectorAll<HTMLButtonElement>('button')].find((x) => x.textContent === 'Accept')!.click();
    await vi.waitFor(() => expect(declared).toHaveBeenLastCalledWith({ serviceKey: 'k8s:x/shop/Deployment/legacy-billing', accept: [], fromDraft: { tag: 'draft-3', digest: 'sha256:d' } }));
    unmount(frame); ui.dialog = null;
    declared.mockRestore(); accepted.mockRestore();
  });

  it('contract: Compare two revisions opens the compare of the two picked; the Audit log is about the revision', () => {
    history.replaceState(null, '', '#/services/payments-service/contract');
    const d = { meta, entityStatus: es, entity: { kind: 'revision', key: 'payments-service@sha256:acc9', label: 'payments-service 2.1.0' }, revision: { version: '2.1.0', current: true, valid: true } };
    const hist = { revisions: 2, matching: 2, completeness: 'complete', groups: [{ label: '2.1', steps: [{ key: 'a', version: '2.0.0', class: 'compatible' }, { key: 'b', version: '2.1.0', class: 'compatible' }] }] };
    const m = contractModel(d as never, 'payments-service', hist as never, code, undefined, aud(0, 'payments-service 2.1.0') as never);
    // the history section is historySection over the history read for the address
    app = mount(ViewContract, { target: document.body, props: { m: { ...m, hread: { full: hist, win: hist, a: 0, b: 0 } } as never } });
    flushSync();
    expect(heads()).toContain('How has this contract changed over time?');
    expect(heads()).toContain('Compare two revisions');
    expect(heads()).toContain('Audit log');
    expect([...document.querySelectorAll('.pick')].map((b) => b.getAttribute('aria-label'))).toEqual(['A/B: pick 2.1.0 for compare', 'A/B: pick 2.0.0 for compare']);
    document.querySelector<HTMLInputElement>('form.hcmp input[name=a]')!.value = '2.0.0';
    document.querySelector<HTMLInputElement>('form.hcmp input[name=b]')!.value = '2.1.0';
    document.querySelector<HTMLButtonElement>('form.hcmp button[type=submit]')!.click();
    expect(decodeURIComponent(location.hash)).toBe('#/services/payments-service/changes?compare=2.0.0..2.1.0');
  });

  it('external: an unclaimed system offers Take ownership', () => {
    const m = { kind: 'external', name: 'stripe', label: 'Stripe', cls: 'vendor-api', meta, consumers: [], owner: { state: 'known', team: null }, vendor: null, sources: [], change: null, code };
    app = mount(ViewExternal, { target: document.body, props: { m: m as never } });
    flushSync();
    expect(document.querySelector('[data-declare="external:stripe"]')!.textContent).toBe('Take ownership');
  });
});

// contracts-20: the server's range verdict reads in the page's words, so every dependency counts under one filter
describe('rangeOf', () => {
  it('maps satisfied and unsatisfied and keeps anything else unknown', async () => {
    const { rangeOf } = await import('./entity.ts');
    expect(['satisfied', 'unsatisfied', 'unknown', undefined, 'weird'].map(rangeOf)).toEqual(['in-range', 'out-of-range', 'unknown', 'unknown', 'unknown']);
  });
});

describe('isSecretRef', () => {
  it('reads a ${...} reference and a vault:// path as a secret ref, a plain value as none', () => {
    expect(isSecretRef('${DB_PASSWORD}')).toBe(true);
    expect(isSecretRef('vault://secret/acme/payments-reconciler/password')).toBe(true);
    expect(isSecretRef('postgresql://db:5432/x')).toBe(false);
    expect(isSecretRef('vault://')).toBe(false);
  });
});

describe('targetParts', () => {
  it('names the workload of a key in fewer segments by its last one, never empty', () => {
    expect(targetParts('uid-1/prod/Deployment/payments').name).toBe('payments');
    expect(targetParts('demo/kubernetes/checkout').name).toBe('checkout');
  });
});

// one drill key everywhere (#600 M15r): an entity page's problem row opens the drill Home opens for the same item
describe('toProblem', () => {
  it('keys each row by the finding catalog\'s itemPk', async () => {
    const { toProblem } = await import('./entity.ts');
    const { itemPk } = await import('./findings.ts');
    const items = [
      { fixKey: 'checks:orders:runtime', severity: 'error', category: 'non-compliant', summary: 'fails', service: 'orders' },
      { fixKey: 'range:billing', severity: 'warning', category: 'out-of-range', summary: 'needs ^2', service: 'billing' },
      { fixKey: 'checks:ledger:evidence', severity: 'warning', category: 'stale', summary: 'is stale', service: 'ledger' },
      { fixKey: 'ent:cluster:cluster%3Aprod', severity: 'error', category: 'cluster', summary: 'unreachable', entity: { key: 'cluster:prod', kind: 'cluster', label: 'prod', href: '' } },
      { fixKey: 'ent:external:external%3Astripe', severity: 'warning', category: 'unowned', summary: 'no owner', entity: { key: 'external:stripe', kind: 'external', label: 'stripe', href: '' } },
    ] as never[];
    for (const it of items) expect(toProblem(it).pk).toBe(itemPk(it));
    // the name opens the entity the item is about, not always a service page
    expect(items.map((it) => toProblem(it).href)).toEqual(['#/services/orders', '#/services/billing', '#/services/ledger', '#/clusters/prod', '#/externals/stripe']);
    const { problemsOf } = await import('./home.ts');
    expect(problemsOf([{ fixKey: 'ent:source:source%3Aopencost', severity: 'warning', category: 'stale', summary: 'stopped', entity: { key: 'source:opencost', kind: 'source', label: 'OpenCost', href: '' } }] as never)[0].href).toBe('#/sources/opencost');
  });
});

// cold test 2, C8: a route through another team's gateway says who owns the gateway, that its owner does not accept the
// route (Pacto pins the gateway's published version), and when the two run in no environment in common
describe('gatewayNote', () => {
  it('names the owner and the environments neither shares', () => {
    expect(gatewayNote({ name: 'edge-gateway', owner: 'team-bookings', envs: ['dev', 'staging'] }, { name: 'payments-webhooks', envs: ['test', 'prod'] }))
      .toBe('edge-gateway belongs to team bookings, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team bookings keeps the shared gateway running for every service that routes through it. edge-gateway runs only in dev and staging and payments-webhooks in test and prod: the route serves no environment both run in');
  });
  it('says nothing of environments they share, or that Pacto does not know', () => {
    expect(gatewayNote({ name: 'gw', owner: 'payments', envs: ['test'] }, { name: 'a', envs: ['test', 'prod'] })).toBe('gw belongs to team payments, who do not need to sign: a route is owned by the service the gateway sends traffic to, and team payments keeps the shared gateway running for every service that routes through it');
    expect(gatewayNote({ name: 'gw', owner: '', envs: [] }, { name: 'a', envs: ['test'] })).toBe('gw has no owner Pacto can read; nobody needs to sign the route');
  });
});

// cold test 5 C12: a new service's domain defaults to the one its owning team's services are in, served (pkg/facts
// team.domains, most services first)
describe('teamDomain', () => {
  it('is the first of the served team.domains, else none, and unknown (undefined) when Pacto cannot tell', async () => {
    serveFacts({ 'team.domains|||||team:payments': { total: 2, known: true, rows: ['payments', 'billing'], unit: 'domain' }, 'team.domains|||||team:ops': { total: 0, known: true, rows: [], unit: 'domain' } });
    teamDomain('payments'); teamDomain('nobody'); teamDomain('ops');
    await settle();
    expect(teamDomain('payments')).toBe('payments');
    expect(teamDomain('team-payments'), 'a team- key is the same team').toBe('payments');
    expect(teamDomain('ops'), 'known: none of its services names a domain').toBe('');
    expect(teamDomain('nobody'), 'an answer Pacto cannot tell is unknown, never none').toBeUndefined();
    expect(teamDomain('')).toBeUndefined();
  });
});

// unified audit round 2, V15, audit r3 W17 (RC09): the declare door opens the builder on the declare intent with the
// workload and name, and returns to the service; the builder reads the proposed contract once (declareSeed)
describe('the declare door (V15, W17)', async () => {
  const { declareHref } = await import('./entity.ts');
  it('opens the declare flow on the workload it adopts', () => {
    const h = declareHref({ name: 'legacy-billing', key: 'k8s:' + encodeURIComponent('uid-1/billing/Deployment/legacy-billing') });
    const q = new URLSearchParams(h.split('?')[1]);
    expect(h.startsWith('#/build/service?')).toBe(true);
    expect([q.get('adopt'), q.get('name'), q.get('declare'), q.get('from')]).toEqual(['billing/Deployment/legacy-billing', 'legacy-billing', '1', 'service:legacy-billing']);
  });
});

// cold test 18 R18-42 (RC06): a certificate of a revision not delivered yet reads so, never Being issued
describe('a certificate on the service page (R18-42)', async () => {
  const { certWord } = await import('./entity.ts');
  it('reads not delivered yet before any delivery, then issued', () => {
    expect(certWord('provisioning', '', '1.9.0')).toEqual(['unknown', 'Not delivered yet: comes in 1.9.0']);
    expect(certWord('provisioning', '', '')).toEqual(['warn', 'Being issued']);
    expect(certWord('ready', 'edge-gateway runs in prod', '')).toEqual(['warn', 'Issued, not reachable yet: edge-gateway runs in prod']);
    expect(certWord('', '', '')).toEqual(['unknown', 'Not issued yet: nothing reports on it']);
  });
});
