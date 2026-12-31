// The isometric scenes draw the recorded drawing for the same input (iso.fixtures.json), the nested delivery ladder keeps its order, and the scenes on
// real data never invent a model and never call an unknown fine.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import fixtures from './iso.fixtures.json' with { type: 'json' };
import IsoStage from './IsoStage.svelte';
import IsoModel from './IsoModel.svelte';
import IsoMini from './IsoMini.svelte';
import { readFileSync } from 'node:fs';
import { scene, fits, grown, resized, scaleIn, EDIT_MIN, ladderStack, rowsOf, sat, shapeOf, SHAPE, plateLines, kindOfOffering, kindCls, M, type INode, type IPlat, type IEdge, type Scene, type StackIn } from './geo.ts';
import { neighbourhood, deliveryRungs, ladderRows, versionRunsIn, stagesScene, ladderScene, focusScene } from './scenes.ts';
import { isoDlv, ruleWords, type Gate } from '../data/api/delivery.ts';
import { serveFacts, settle } from '../data/facts.testkit.ts';
import { checksOf, type StepEvaluation } from '../data/api/steps.ts';
import { ringOf } from '../data/api/entity.ts';
import { toneOf, valuesOf } from '../data/states.ts';
import { canonAll } from '../kit/canon.ts';
import { measure } from '../kit/focus.ts';

// the copy's per-character estimates, by the label's font size, so both sides lay out the same widths
const PER: Record<string, number> = { 12: 6.9, 10.5: 5.9, 11: 6.1, 11.5: 6.6 };
measure.width = (t: string, font: string) => t.length * PER[/(\d+(?:\.\d+)?)px/.exec(font)![1]];
import type { ServiceModel } from '../data/api/entity.ts';

// own: recorded from this build (#600 M15r two-line plates), its names already as geo.ts gives them
type Case = { stack?: Omit<StackIn, 'add' | 'plats' | 'edges'>; scene?: Omit<Scene, 'label'>; vb: string; html: string; own?: boolean };
const fx = fixtures as unknown as Record<string, Case>;
const build = (id: string, c: Case): Scene => {
  if (c.scene) return { ...structuredClone(c.scene), label: id };
  const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = [];
  ladderStack({ add: (o) => { o.id = nodes.length; nodes.push(o); return o; }, plats, edges, ...structuredClone(c.stack!) });
  return { nodes, plats, edges, label: id };
};
// The one deliberate difference from the copy: a model's name holds the words its plate shows (axe
// label-content-name-mismatch): the name as the plate draws it, its version range, its state, and the whole name after them
// when the plate shortened it; geo.ts names it so.
const named = (vp: Element) => {
  for (const g of vp.querySelectorAll('g.iso-n[aria-label]')) {
    const [t, k] = [...g.querySelectorAll(':scope > .pl > text')].map((x) => x.textContent ?? '');
    if (t == null) continue;
    const a = g.getAttribute('aria-label')!, cut = a.lastIndexOf(', '), at = a.indexOf(t.replace(/…$/, ''));
    const full = a.slice(at, cut);
    g.setAttribute('aria-label', `${a.slice(0, at)}${t}${k ? ' ' + k : ''}${a.slice(cut)}${t !== full ? `, full name ${full}` : ''}`);
  }
  return vp;
};
const svgOf = (html: string, own = false) => { const t = document.createElement('template'); t.innerHTML = `<svg><g class="vp">${html}</g></svg>`; const vp = t.content.querySelector('.vp')!; return own ? vp : named(vp); };

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const stage = (sc: (o: { far: boolean }) => Scene, more: Record<string, unknown> = {}) => { const host = document.createElement('div'); document.body.append(host); app = mount(IsoStage, { target: host, props: { build: sc, label: 'Test', ...more } }); flushSync(); return host; };

// RECORD=1 writes what this build draws back into iso.fixtures.json (a deliberate change of the drawing), then fails
const RECORD = typeof process !== 'undefined' && process.env.RECORD === '1';
if (RECORD) describe('record', () => it('writes the fixtures', async () => {
  const { writeFileSync } = await import('node:fs');
  const out: Record<string, Case> = {};
  for (const [id, c] of Object.entries(fx)) { const host = stage(() => build(id, c)); out[id] = { ...c, vb: scene(build(id, c)).vb.join(' '), html: host.querySelector('svg.iso-svg .vp')!.innerHTML.replace(/<!---->/g, ''), own: true }; unmount(app!); app = undefined; document.body.innerHTML = ''; }
  writeFileSync(process.cwd() + '/src/app/iso/iso.fixtures.json', JSON.stringify(out, null, 1) + '\n');
  throw new Error('recorded: run again without RECORD');
}));
describe('IsoStage draws the recorded scenes character for character', () => {
  for (const [id, c] of Object.entries(fx)) it(id, () => {
    expect(scene(build(id, c)).vb.join(' ')).toBe(c.vb);
    const host = stage(() => build(id, c));
    expect(canonAll(host.querySelector('svg.iso-svg .vp')!)).toBe(canonAll(svgOf(c.html, c.own)));
  });
});

describe('the label pass', () => {
  it('leaves no shown label touching another label or a model other than its own', () => {
    for (const [id, c] of Object.entries(fx)) {
      const { occ } = scene(build(id, c));
      const labels = occ.filter((o) => !o.id);
      for (const a of labels) for (const b of occ) if (a !== b && sat(a.q, b.q)) throw new Error(`${id}: a label overlaps ${b.id ? 'model ' + b.id : 'a label'}`);
    }
  });
});

describe('ladderStack draws the ladder as steps on one track (feedback 7)', () => {
  const sc = () => build('nested-ladder', fx['nested-ladder']);
  it('stands each step one low notch above the one before, in promotion order, on one district', () => {
    const p = sc().plats; const rungs = p.filter((x) => x.cls?.startsWith('rung'));
    expect(rungs.map((r) => r.label)).toEqual(['dev', 'staging', 'audit', 'production']);
    rungs.forEach((r, i) => { expect(r.h, 'height is the order only').toBeCloseTo(r.z!); if (i) { expect(r.x, 'left to right').toBeGreaterThan(rungs[i - 1].x + rungs[i - 1].w); expect(r.z! - rungs[i - 1].z!, 'one notch, never more').toBeCloseTo(rungs[1].z! - rungs[0].z!); } });
    expect(Math.max(...rungs.map((r) => r.z!)), 'a low cap').toBeLessThanOrEqual(1);
    expect(p.filter((x) => x.cls === 'base')).toHaveLength(1);
    expect(p.every((x) => x.label), 'no unnamed box').toBe(true);
  });
  // a step is a control under its clusters: its front stays free in front of every cluster and the track, so some of it
  // is on top at any zoom (crawl, x-build-ladder at 390 px: a phone's far view left it no point to click)
  it('keeps a free front on every step, in front of its clusters and clear of the track', () => {
    const S = sc(); const rungs = S.plats.filter((x) => x.cls?.startsWith('rung'));
    const yT = S.edges.find((e) => e.cls === 'track')!.path![0][1];
    for (const r of rungs) {
      const on = S.plats.filter((c) => c.cls?.startsWith('cluster') && c.x >= r.x && c.x + c.w <= r.x + r.w);
      const front = Math.max(r.y, ...on.map((c) => c.y + c.d));
      expect(yT - front, `${r.label}: the free strip between its clusters and the track`).toBeGreaterThanOrEqual(1.5);
    }
  });
  it('joins every step to the next with a track and stands each gate across it as a barrier that opens the gate', () => {
    const S = sc(); const rungs = S.plats.filter((x) => x.cls?.startsWith('rung'));
    const tr = S.edges.filter((e) => e.cls === 'track');
    expect(tr).toHaveLength(rungs.length - 1);
    tr.forEach((e, i) => { const xs = e.path!.map((q) => q[0]); expect(xs[0]).toBeLessThan(rungs[i + 1].x); expect(xs.at(-1)!).toBeGreaterThan(rungs[i + 1].x); expect(e.path!.at(-1)![2]).toBeGreaterThan(e.path![0][2]); });
    const gates = S.nodes.filter((n) => n.kind.startsWith('gate-'));
    expect(gates.length).toBeGreaterThan(0);
    for (const g of gates) { expect(g.kind).toBe(g.state === 'ok' ? 'gate-open' : 'gate-closed'); expect(g.kl).toMatch(/^gate · (open|closed|failed|state unknown)/); expect(g.focus).not.toBe(false); const y = tr[0].path![0][1]; expect(g.y).toBeCloseTo(y); }
  });
  it('marks reached, now and ahead and folds a fourth cluster into a chip', () => {
    const p = sc().plats.filter((x) => x.cls?.startsWith('rung'));
    expect(p.map((r) => r.cls)).toEqual(['rung reached', 'rung now', 'rung ahead', 'rung ahead']);
    expect(p[2].flags).toEqual([expect.objectContaining({ text: '+2 clusters', href: '#/stages/svc/audit' })]);
    expect(build('x', fx['nested-ladder-expanded']).plats.flatMap((r) => r.flags ?? [])).toEqual([]);
  });
  it('makes only problems glow and mutes what is ahead', () => {
    const n = sc().nodes;
    expect(n.filter((x) => x.halo).every((x) => x.state !== 'ok')).toBe(true);
    expect(n.filter((x) => x.dim).every((x) => x.state === 'ok')).toBe(true);
  });
});

// RC10: a service's callers are the served service.callers (pkg/facts Callers), each row dressed (callerRow); a test names
// them with their dress, and callersServed answers the fact with those rows, as the server would
type Called = { name: string; state: string; domain?: string; compatibility?: string; recon?: 'both' | 'declared' | 'observed' };
// the compliance status the server words with a tone (pkg/facts States compliance.status), as a caller row serves it
const statusOf = (tone: string) => valuesOf('compliance.status').find((v) => toneOf('compliance.status', v) === tone && tone !== 'unknown');
const rowOf = ({ name, state, ...d }: Called) => { const status = statusOf(state); return new URLSearchParams({ name, ...(status ? { status } : {}), ...(state === 'inferred' ? { inferred: 'true' } : {}), ...d }).toString(); };
const callersServed = (cs: Called[], more: Record<string, unknown> = {}) => serveFacts({ 'service.callers': { total: cs.length, known: true, rows: cs.map(rowOf), unit: 'caller' }, ...more } as never);
const consumersOf = (m: ServiceModel) => (m as unknown as { consumers?: Called[] }).consumers ?? [{ name: 'web', state: 'warn', domain: 'shop' }];
const svc = (o: Partial<ServiceModel> & { consumers?: Called[] } = {}): ServiceModel => ({
  name: 'checkout', version: '1.2.0', state: 'ok', team: 'team-a', domain: 'shop', callers: { key: 'service.callers', object: o.name ?? 'checkout' }, deps: [{ name: 'orders', ext: false, required: true, compatibility: '^2.0.0', rangeStatus: 'in-range', recon: 'both', status: undefined, domain: 'shop' }],
  claims: [], targets: [], dlv: null, origin: undefined, ...o,
} as unknown as ServiceModel);
// drawn: the neighbourhood once the served callers (the test's dressed rows) have landed
const drawn = async (m: ServiceModel, opt: Parameters<typeof neighbourhood>[1] = {}) => {
  callersServed(consumersOf(m));
  neighbourhood(m, opt); await settle();
  return neighbourhood(m, opt);
};

describe('the scenes on real data', () => {
  it('draws no provider, registry or agent Pacto did not read, and calls a dependency with no status unknown', async () => {
    const sc = await drawn(svc());
    expect(sc.nodes.map((n) => n.kind).sort()).toEqual(['owner', 'service', 'service', 'service']);
    expect(sc.nodes.find((n) => n.name === 'orders')!.state).toBe('unknown');
    expect(sc.plats.map((p) => p.label)).not.toContain('Providers');
    // r5 M4: the caption says what is drawn in plain words, never '4 models on 2 platforms'
    expect(sc.note).not.toMatch(/model|platform/);
    expect(sc.note).toMatch(/^Each box is a service, team, offering or environment, standing in its group\./);
  });
  it('draws the offerings it consumes and who provides them', () => {
    const sc = neighbourhood(svc({ claims: [{ offering: 'postgresql', provider: 'pg-operator', phase: 'unknown', tone: 'unknown', word: "Can't tell", required: true, compatibility: '' }] }));
    expect(sc.nodes.find((n) => n.name === 'postgresql')).toMatchObject({ kind: 'offering-database', state: 'unknown' });
    expect(sc.nodes.find((n) => n.name === 'pg-operator')!.kind).toBe('producer');
  });
  const dlv: ServiceModel['dlv'] = { ladder: { id: 'l', name: 'default', path: ['dev', 'staging', 'prod'] },
    rows: [{ env: 'prod', cluster: 'eu', ver: '1.1.0' }, { env: 'dev', cluster: 'this cluster', ver: '' }, { env: 'staging', cluster: 'eu', state: 'waiting', tone: 'attention', ver: '1.2.0' }], from: 'stages', why: '',
    // each environment's tone as the server draws it (counts.byEnvironment tone)
    tones: { dev: 'ok', staging: 'attention', prod: 'ok' },
    // each step's gates as the server evaluates them (GET /api/delivery/steps): the drawing reads these, never the ladder's
    steps: [{ environment: 'staging', gates: [{ type: 'readiness', rule: '', in: true, result: 'pass', platform: true }], counts: { total: 1, platform: 1, in: 1, inPlatform: 1 } }, { environment: 'prod', gates: [{ type: 'person', rule: '', in: true, result: 'waiting', platform: true }], counts: { total: 1, platform: 1, in: 1, inPlatform: 1 } }] as never };
  it('orders the rungs by the ladder, gates each step from the read and stands now where the version runs', async () => {
    // each step's tone is served (pkg/facts step.tone over the step evaluation)
    const { serveFacts, settle } = await import('../data/facts.testkit.ts');
    serveFacts({ 'step.tone|||||checkout/staging': { total: 1, known: true, rows: ['ok'], unit: 'tone' }, 'step.tone|||||checkout/prod': { total: 1, known: true, rows: ['wait'], unit: 'tone' } });
    deliveryRungs(svc({ dlv, targets: [] }));
    await settle();
    const t = (env: string, version: string) => ({ key: 'k/' + env, name: 'w-' + env, cluster: 'eu', ns: 'n', state: 'ok', comp: 'Compliant', env, version, match: 'exact', findings: 0, first: '' });
    const d = deliveryRungs(svc({ dlv, targets: [t('staging', '1.2.0'), t('prod', '1.1.0')] }))!;
    expect(d.rungs.map((r) => r.env.name)).toEqual(['dev', 'staging', 'prod']);
    expect(d.rungs.map((r) => r.gate?.state ?? null)).toEqual([null, 'ok', 'attention']);
    // feedback 7: a barrier opens its own gate's drill-down, and each step says what runs there
    expect(d.rungs[2].gate!.href).toBe('#/build/path?focus=' + encodeURIComponent('env:prod/gate:l:staging>prod'));
    expect(d.rungs.map((r) => r.runs)).toEqual(['nothing read running', 'v1.2.0', 'v1.1.0']);
    expect(d.rungs[1].env.state).toBe('attention');
    expect(d.now).toBe(1);
    expect(d.rungs[0].clusters![0]).toMatchObject({ name: 'this cluster', state: 'unknown', href: null });
    expect(deliveryRungs(svc())).toBeNull();
    expect(stagesScene(svc({ dlv })).plats.filter((p) => p.cls?.startsWith('rung')).map((p) => p.href)).toEqual(['#/stages/checkout/dev', '#/stages/checkout/staging', '#/stages/checkout/prod']);
  });
  // #600 M15n: a tall dependency column pushed the ladder down and an empty bridge slab filled the gap to the service
  it('draws no slab with no model and no label, and joins the service to its ladder with a conduit', () => {
    const dep = (name: string, domain: string) => ({ name, ext: false, required: true, compatibility: '^1.0.0', rangeStatus: 'in-range', recon: 'both', domain });
    const sc = neighbourhood(svc({ dlv, deps: ['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((n, i) => dep(n, ['pay', 'platform', 'data'][i % 3])) as never }));
    const on = (p: (typeof sc.plats)[number]) => sc.nodes.some((n) => n.x! >= p.x && n.x! <= p.x + p.w && n.y! >= p.y && n.y! <= p.y + p.d);
    expect(sc.plats.filter((p) => !p.label && !on(p))).toEqual([]);
    const me = sc.nodes.find((n) => n.sel)!, lad = sc.nodes.find((n) => n.kind === 'ladder')!;
    expect(sc.edges.find((e) => e.ids === `${me.id} ${lad.id}`)).toMatchObject({ cls: 'delivers', label: 'follows' });
  });
  it('labels each call with the range it accepts, and a call no contract declares as inferred', async () => {
    const sc = await drawn(svc({ consumers: [{ name: 'web', state: 'ok', domain: 'shop', compatibility: '^1.2.0', recon: 'both' }, { name: 'audit', state: 'ok', domain: 'shop', recon: 'observed' }], deps: [{ name: 'orders', ext: false, required: true, compatibility: '^2.0.0', rangeStatus: 'in-range', recon: 'observed', domain: 'shop' }] as never }));
    expect(sc.edges.map((e) => [e.label, e.cls]).filter(([l]) => l !== 'owns')).toEqual([['accepts ^1.2.0', 'called'], ['inferred', 'called inferred'], ['inferred', 'calls inferred']]);
  });
  it('groups a focus by environment from the environments the focus read names (#600 M15r)', async () => {
    const m = svc({ consumers: [{ name: 'web', state: 'ok', domain: 'shop', recon: 'both' }, { name: 'batch', state: 'ok', domain: 'shop', recon: 'both' }], runsIn: { web: ['prod'] } } as never);
    const labels = (await drawn(m, { by: 'env' })).plats.map((p) => p.label);
    expect(labels).toContain('prod');
    expect(labels).toContain('Where it runs is not read');
    expect(neighbourhood(m).plats.map((p) => p.label)).not.toContain('prod');
  });
  it('places a model that runs in several environments in each of them, each with its call (#600 M15s)', async () => {
    const m = svc({ consumers: [{ name: 'web', state: 'ok', domain: 'shop', recon: 'both' }], runsIn: { web: ['staging', 'prod'] } } as never);
    const sc = await drawn(m, { by: 'env' });
    expect(sc.plats.map((p) => p.label)).toEqual(expect.arrayContaining(['staging', 'prod']));
    const webs = sc.nodes.filter((n) => n.name === 'web');
    expect(webs).toHaveLength(2);
    const me = sc.nodes.find((n) => n.sel)!;
    for (const w of webs) expect(sc.edges.some((e) => e.ids === `${w.id} ${me.id}`)).toBe(true);
  });
  it('ladderRows: each rung in ladder order opens its Stage, with the gate into it, its versions and its worst compliance', async () => {
    const { serveFacts, settle } = await import('../data/facts.testkit.ts');
    serveFacts({ 'step.tone|||||checkout/staging': { total: 1, known: true, rows: ['ok'], unit: 'tone' }, 'step.tone|||||checkout/prod': { total: 1, known: true, rows: ['wait'], unit: 'tone' } });
    ladderRows(svc({ dlv, targets: [] }));
    await settle();
    const t = (env: string, version: string, comp = 'Compliant') => ({ key: 'k/' + env, name: 'w-' + env, cluster: 'eu', ns: 'n', state: 'ok', comp, env, version, match: 'exact', findings: 0, first: '' });
    const L = ladderRows(svc({ dlv, targets: [t('staging', '1.2.0', 'Warning'), t('prod', '1.1.0')] }))!;
    expect(L.from).toBe('stages');
    expect(L.rows.map((r) => [r.env, r.href, r.vers, r.comp, r.gate?.tone ?? null])).toEqual([
      ['dev', '#/stages/checkout/dev', [], 'Unknown', null], ['staging', '#/stages/checkout/staging', ['1.2.0'], 'Warning', 'ok'], ['prod', '#/stages/checkout/prod', ['1.1.0'], 'Compliant', 'wait']]);
    expect(L.rows[0].clusters).toEqual([{ name: 'this cluster', href: '' }]);
    // cold test 10 C16: where a version runs is read from these same rows
    const m = svc({ dlv, targets: [t('staging', '1.2.0', 'Warning'), t('prod', '1.1.0')] });
    expect([versionRunsIn(m, '1.2.0'), versionRunsIn(m, '1.1.0'), versionRunsIn(m, '9.9.9')]).toEqual([['staging'], ['prod'], []]);
    expect(versionRunsIn(svc({ dlv: null, targets: [] }), '1.2.0'), 'no delivery read: nowhere known').toEqual([]);
  });
  it('with no Stage read, the rungs are where its targets run: each opens its target, no gate, and the scenes say so', () => {
    const t = (env: string, cluster: string, comp: string) => ({ key: `u/${env}/Deployment/checkout`, name: 'checkout', cluster, ns: env, state: 'ok', comp, env, version: '1.2.0', match: 'exact', findings: 0, first: '' });
    const targets = [t('staging', 'production', 'Compliant'), t('production', 'production', 'NonCompliant'), { ...t('', 'production', 'Unknown'), key: 'u/x/Deployment/checkout' }];
    const env = { environments: [], ladders: [{ id: 'l', name: 'default', stations: ['staging', 'production'], services: 0, provenance: 'declared', source: '', segments: [{ from: 'staging', to: 'production', gates: [{ type: 'approval', state: 'holding', rule: 'one approval' }] }] }] };
    const d = isoDlv(env as never, 'checkout', targets);
    expect(d.ladder, 'a served ladder carries no gates').not.toHaveProperty('gates');
    expect(d).toMatchObject({ from: 'targets', ladder: { name: 'default' }, why: 'No Stage delivers checkout, so these are the environments its targets report.' });
    expect(d.rows.map((r) => r.env)).toEqual(['staging', 'production']);
    expect(isoDlv(null, 'checkout', targets).why).toMatch(/^Pacto reads no Stage of checkout here/);
    // an approved change on its way is rolling out; one that waits for a person is not
    const mv = (environment: string, state: string, service = 'checkout') => ({ service, environment, state });
    expect(isoDlv({ ...env, moving: [mv('production', 'moving'), mv('staging', 'waiting'), mv('production', 'verifying'), mv('dev', 'moving', 'ledger')] } as never, 'checkout', targets).rolling).toEqual(['production']);
    const m = svc({ dlv: d, targets });
    const L = ladderRows(m)!;
    expect(L.rows.map((r) => [r.env, r.stage, r.href, r.comp, r.gate])).toEqual([['staging', false, '#/targets/u/staging/Deployment/checkout', 'Compliant', null], ['production', false, '#/targets/u/production/Deployment/checkout', 'NonCompliant', null]]);
    const R = deliveryRungs(m)!;
    expect(R.rungs.map((r) => [r.env.state, r.env.href, r.stages!.length, r.targets!.length])).toEqual([['ok', '#/targets/u/staging/Deployment/checkout', 0, 1], ['breaking', '#/targets/u/production/Deployment/checkout', 0, 1]]);
    // the neighbourhood draws them too, and the Stage page scene opens the targets, never a Stage that is not there
    expect(neighbourhood(m).plats.filter((p) => p.cls?.startsWith('rung')).map((p) => p.label)).toEqual(['staging', 'production']);
    const sc = stagesScene(m);
    expect(sc.plats.filter((p) => p.cls?.startsWith('rung')).map((p) => p.href)).toEqual(['#/targets/u/staging/Deployment/checkout', '#/targets/u/production/Deployment/checkout']);
    expect(sc.note).toContain('No Stage delivers checkout');
  });
  it('draws a Build ladder with its declared offerings and the services that provide them', () => {
    const sc = ladderScene({ id: 'l', name: 'default', path: ['dev', 'prod'], gates: {}, services: 3 }, [{ id: 'dev', name: 'dev', envs: [{ name: 'eu', st: 'held' }] }], [{ n: 'redis', v: '7', life: 'active', prov: 'declared', src: 'provided by cache-svc' }, { n: 'seen', v: '', life: 'unknown', prov: 'inferred', src: '' }]);
    // the cluster is an area on its step, named on it, never a model
    expect(sc.nodes.map((n) => n.name)).toEqual(['default', 'redis', 'cache-svc']);
    expect(sc.plats.filter((p) => p.ent === 'cluster:eu').map((p) => p.label)).toEqual(['eu']);
    expect(sc.plats.find((p) => p.label === 'dev')!.state).toBe('attention');
  });
  it('folds a ladder carrying more than seven offerings into six and a "More offerings" model that lists the rest', () => {
    const offs = Array.from({ length: 16 }, (_, i) => ({ n: `off-${i}`, v: '1', life: 'active', prov: 'declared', src: `provided by off-${i}` }));
    const sc = ladderScene({ id: 'l', name: 'default', path: ['dev', 'prod'], gates: {}, services: 3 }, [{ id: 'dev', name: 'dev', envs: [{ name: 'eu', st: 'ok' }] }], offs as never);
    const agg = sc.nodes.find((n) => n.more)!;
    expect([agg.name, sc.nodes.filter((n) => n.kl === 'offering').length]).toEqual(['More offerings', 6]);
    expect(sc.more![agg.more!].items.map((x) => x.name)).toEqual(offs.slice(6).map((o) => o.n));
  });
  it('draws a focus spec with the entity in the middle and its kinds from its links', () => {
    const sc = focusScene({ center: { label: 'shop', tone: 'ok' }, lt: 'Teams', left: [{ label: 'team-a', ent: 'team:team-a' }], rt: 'Services', right: [{ label: 'checkout', ent: 'svc:checkout', tone: 'err' }, { label: 'x', more: true }] }, 'domain');
    expect(sc.nodes.map((n) => [n.name, n.kind, n.state])).toEqual([['shop', 'domain', 'ok'], ['team-a', 'owner', 'ok'], ['checkout', 'service', 'breaking']]);
    expect(sc.edges.map((e) => e.cls)).toEqual(['called', 'breaking']);
  });
  it('folds a focus side past seven into a "More" model that lists the rest, never a table', () => {
    const right = Array.from({ length: 12 }, (_, i) => ({ label: `s-${i}`, ent: `svc:s-${i}` }));
    const sc = focusScene({ center: { label: 'shop', tone: 'ok' }, rt: 'Services', right: [...right, { label: '30 more', more: true }] }, 'domain');
    const agg = sc.nodes.find((n) => n.more)!;
    // the aggregate counts nothing itself: the page's heading carries the served figure, the spec's own fold keeps its words
    expect(agg.name).toBe('More');
    expect(sc.more![agg.more!]).toMatchObject({ title: 'More · services', note: '30 more on the page this drawing is on.' });
    expect(sc.more![agg.more!].items.map((i) => i.name)).toEqual(right.slice(6).map((r) => r.label));
    expect(sc.note).not.toMatch(/table/);
  });
  it('draws a folded side worst first, so a problem never hides behind "+N more"', () => {
    const right = Array.from({ length: 12 }, (_, i) => ({ label: `s-${i}`, ent: `svc:s-${i}`, ...(i === 10 ? { tone: 'err' } : {}) }));
    const sc = focusScene({ center: { label: 'shop', tone: 'ok' }, rt: 'Services', right }, 'domain');
    expect(sc.nodes.filter((n) => n.name.startsWith('s-')).map((n) => n.name)).toEqual(['s-10', 's-0', 's-1', 's-2', 's-3', 's-4']);
  });
});

// #600 M15n2: a fan-in or fan-out service is drawn compact at any cardinality: domains on grid platforms packed in rows and
// columns, past what fits an aggregate "+N more" that lists the rest, labels never overlapping, clipped or shortened, and
// the drawing never a thin line (aspect and ink bounds)
describe('the neighbourhood scales', () => {
  const dep = (name: string, domain: string, compatibility = '^1.0.0') => ({ name, ext: false, required: true, compatibility, rangeStatus: 'in-range', recon: 'both', domain });
  const caller = (name: string, domain: string, state = 'ok') => ({ name, state, domain, compatibility: '^1.0.0', recon: 'both' as const });
  const holds = (sc: Scene) => {
    const L = scene(sc); const out: string[] = [];
    const { aspect, ink } = shapeOf(L);
    if (aspect > SHAPE.aspect) out.push(`aspect ${aspect.toFixed(2)}`);
    if (ink < SHAPE.ink) out.push(`ink ${ink.toFixed(3)}`);
    const labels = L.occ.filter((o) => !o.id);
    for (const a of labels) for (const b of L.occ) if (a !== b && sat(a.q, b.q)) out.push(`a label overlaps ${b.id ? 'model ' + b.id : 'a label'}`);
    for (const p of sc.plats) if (p.label && !L.signs.some((g) => g.text === p.label)) out.push(`platform ${p.label} draws no signpost`);
    for (const g of L.signs) if (/…$|\.\.$/.test(g.text)) out.push(`signpost ${g.text} is shortened`);
    for (const e of L.edges) if (e.lb && !e.lb.hide && /…$|\.\.$/.test(e.lb.text)) out.push(`conduit label ${e.lb.text} is shortened`);
    const on = (p: IPlat) => sc.nodes.some((n) => n.x! >= p.x && n.x! <= p.x + p.w && n.y! >= p.y && n.y! <= p.y + p.d);
    for (const p of sc.plats) if (!p.label && !on(p)) out.push('a platform with no model and no label');
    if (/table/i.test(sc.note || '')) out.push('the note sends the reader to a table');
    return out;
  };
  const reach = (sc: Scene) => new Set([...sc.nodes.filter((n) => !n.more).map((n) => n.name), ...Object.values(sc.more ?? {}).flatMap((m) => m.items.map((i) => i.name))]);
  const DOMS = ['search', 'risk', 'reviews', 'pricing', 'messaging', 'mobile', 'media', 'loyalty', 'identity', 'commerce', 'content', 'analytics', 'growth'];
  it('draws a fan-in of 13 one-caller domains on one compact platform, never a line of one-model platforms', async () => {
    const consumers = DOMS.map((d) => caller(`${d}-svc`, d));
    const sc = await drawn(svc({ name: 'api-gateway', domain: 'platform', consumers, deps: [dep('auth-service', 'identity'), dep('orders', 'commerce'), dep('payments-service', 'payments')] as never }));
    expect(holds(sc)).toEqual([]);
    const callers = sc.plats.filter((p) => sc.nodes.some((n) => DOMS.some((d) => n.name === `${d}-svc`) && n.x! >= p.x && n.x! <= p.x + p.w && n.y! >= p.y && n.y! <= p.y + p.d));
    expect(callers.map((p) => p.label)).toEqual(['One platform for all domains']);
    expect(DOMS.every((d) => reach(sc).has(`${d}-svc`))).toBe(true);
    // every caller accepts ^1.0.0: the label shows once, the other conduits say it on hover
    const shown = sc.edges.filter((e) => e.cls === 'called' && e.label === 'accepts ^1.0.0' && !e.hover);
    expect(shown).toHaveLength(1);
    expect(sc.note).not.toMatch(/table/);
  });
  for (const n of [10, 100, 1000]) it(`holds at ${n} callers and ${n} dependencies over many domains, the rest one "+N more" away`, async () => {
    const consumers = Array.from({ length: n }, (_, i) => caller(`c-${i}`, `d-${i % 37}`, i % 11 ? 'ok' : 'err'));
    const deps = Array.from({ length: n }, (_, i) => dep(`p-${i}`, `e-${i % 23}`, `^${i % 3}.0.0`));
    // the callers' aggregate says the served service.callers past the models drawn; the dependencies' side, which no fact
    // counts as drawn, names what it holds
    serveFacts({ 'service.callers': { total: n, known: true, rows: consumers.map(rowOf), unit: 'caller' } });
    neighbourhood(svc({ consumers, deps: deps as never, dlv: null })); await settle();
    const sc = neighbourhood(svc({ consumers, deps: deps as never, dlv: null }));
    expect(holds(sc)).toEqual([]);
    const all = reach(sc);
    expect(consumers.every((c) => all.has(c.name)) && deps.every((d) => all.has(d.name))).toBe(true);
    expect(sc.nodes.length).toBeLessThanOrEqual(2 * 16 + 3);
    const agg = sc.nodes.filter((x) => x.more);
    if (n > 16) {
      expect(agg).toHaveLength(2);
      // the problems are drawn first, and an aggregate is as bad as the worst it holds
      expect(sc.nodes.filter((x) => /^c-/.test(x.name) && x.state === 'breaking')).toHaveLength(Math.min(15, consumers.filter((c) => c.state === 'err').length));
      expect(agg[0]).toMatchObject({ name: `+${(n - 15).toLocaleString('en-US')} more callers`, href: null });
      expect(agg[1]).toMatchObject({ name: 'More dependencies', href: null });
    } else expect(agg).toHaveLength(0);
  });
  it('draws the served callers as their rows dress them (a source observed them and no contract declares them), and one more hop from the focus read (ringOf) on request', async () => {
    const ref = (key: string, businessDomain?: string) => ({ key, label: key, kind: 'service', businessDomain });
    const node = (key: string, x: object = {}) => ({ key, name: key, href: '/api/x', x: 0, y: 0, ...x });
    const ans = { columns: [{ hop: -2, total: 3, nodes: [node('edge-proxy')] }, { hop: -1, total: 3, nodes: [node('web'), node('audit-log', { inferred: true }), node('shop/Deployment', { inferred: true })] }, { hop: 1, total: 1, nodes: [node('orders')] }, { hop: 2, total: 1, nodes: [node('ledger')] }],
      edges: [{ from: ref('edge-proxy', 'edge'), to: ref('web', 'shop') }, { from: ref('web', 'shop'), to: ref('payments-service') }, { from: ref('audit-log', 'ops'), to: ref('payments-service') }, { from: ref('shop/Deployment'), to: ref('payments-service') }, { from: ref('payments-service'), to: ref('orders', 'shop') }, { from: ref('orders', 'shop'), to: ref('ledger', 'finance') }] };
    const base = svc({ name: 'payments-service', consumers: [caller('web', 'shop'), { name: 'audit-log', state: 'inferred', domain: 'ops', recon: 'observed' }, { name: 'shop/Deployment', state: 'inferred', recon: 'observed' }], deps: [dep('orders', 'shop')] as never });
    const r = ringOf(ans as never);
    expect(r).not.toHaveProperty('callerDress');
    expect(r.far).toMatchObject({ callers: [{ name: 'edge-proxy', domain: 'edge' }], callees: [{ name: 'ledger', domain: 'finance' }], callersTotal: 3, calleesTotal: 1 });
    const m = { ...base, ...r };
    const sc = await drawn(m);
    expect(sc.nodes.find((n) => n.name === 'audit-log')).toMatchObject({ state: 'unknown' });
    expect(sc.edges.filter((e) => e.label === 'inferred' && e.cls === 'called inferred').map((e) => !!e.hover)).toEqual([false, true]); // the second says it on hover
    expect(sc.nodes.some((n) => n.name === 'edge-proxy')).toBe(false);
    expect(sc.far).toBe(true);
    const wide = neighbourhood(m, { far: true });
    expect(holds(wide)).toEqual([]);
    const id = (name: string) => wide.nodes.find((n) => n.name === name)!.id;
    expect(wide.edges.find((e) => e.ids === `${id('edge-proxy')} ${id('web')}`)).toMatchObject({ cls: 'called', label: 'calls' });
    expect(wide.edges.find((e) => e.ids === `${id('orders')} ${id('ledger')}`)).toMatchObject({ cls: 'calls' });
    // the callers of callers Pacto does not list are counted in the side panel, never invented
    const big = neighbourhood({ ...m, far: { ...r.far, callers: Array.from({ length: 20 }, (_, i) => ({ name: `f-${i}`, domain: 'edge', state: 'ok' })), callersTotal: 30 } }, { far: true });
    expect(holds(big)).toEqual([]);
    expect(Object.values(big.more!).find((x) => /callers of callers/.test(x.title))!.note).toMatch(/^10 more Pacto does not list here/);
  });
  // #452 composable blocks: a head and its parts are one box until one more hop unfolds them, every word and tone the
  // server's (fleet ServiceParts)
  type Tone = 'ok' | 'warn' | 'err' | 'unknown';
  const cfg = (configuration: string, title = configuration, tone: Tone = 'ok', offering = 'o-' + configuration) => ({ configuration, title, offering, tone, word: tone === 'ok' ? 'OK' : "Can't tell" });
  const hd = (c: ReturnType<typeof cfg>, parts: ReturnType<typeof cfg>[], worst: Tone = 'ok', said = '') => ({ ...c, parts, worst, said });
  const stack = (o: Partial<NonNullable<ServiceModel['stack']>> = {}): NonNullable<ServiceModel['stack']> => ({ heads: [hd(cfg('obs', 'Telemetry store'), ['db', 'store', 'route', 'cert', 'dns', 'login', 'route2', 'cert2', 'dns2', 'store2'].map((n) => cfg(n)), 'ok', '10 parts, all Ready')], shared: [], empty: [], ...o });
  it('scene folds parts under their head', () => {
    const m = svc({ name: 'obs-platform', stack: stack() });
    const sc = neighbourhood(m);
    const head = sc.nodes.find((n) => n.name === 'Telemetry store')!;
    expect(head).toMatchObject({ state: 'ok', kl: '▸ 10 parts, all Ready', href: '#/offerings/o-obs' });
    expect(sc.nodes.some((n) => n.name === 'db')).toBe(false);
    expect(sc.far).toBe(true);
    expect(sc.note).toMatch(/Show one more hop to unfold the parts/);
    expect(holds(sc)).toEqual([]);
    const notReady = neighbourhood(svc({ stack: stack({ heads: [hd(cfg('obs', 'Telemetry store'), [cfg('db', 'db', 'err'), cfg('store', 'store', 'unknown'), cfg('route')], 'err', '3 parts, 2 not Ready')] }) }));
    expect(notReady.nodes.find((n) => n.name === 'Telemetry store')).toMatchObject({ state: 'breaking', kl: '▸ 3 parts, 2 not Ready' });
    const wide = neighbourhood(m, { far: true });
    expect(holds(wide)).toEqual([]);
    const h = wide.nodes.find((n) => n.name === 'Telemetry store')!;
    expect(h.kl).toBe('▾ 10 parts, all Ready');
    const db = wide.nodes.find((n) => n.name === 'db')!;
    expect(wide.edges.find((e) => e.ids === `${h.id} ${db.id}`)).toMatchObject({ label: 'needs' });
    expect(wide.plats.map((p) => p.label)).toContain('Parts of Telemetry store');
    // no name is hard-coded: the words are the configuration names and titles the data gives
    expect(readFileSync('src/app/iso/scenes.ts', 'utf8')).not.toMatch(/lgtm|'gateway'|observability-stack/);
  });
  it('a stack whose needs were not all read draws one unknown box saying why', () => {
    const sc = neighbourhood(svc({ name: 'obs-platform', stack: stack({ unread: 'the needs of db (no schema) were not read, so what they need is unknown' }) }));
    expect(sc.nodes.find((n) => n.name === 'Parts unknown')).toMatchObject({ state: 'unknown', sub: 'the needs of db (no schema) were not read, so what they need is unknown', href: null });
    expect(neighbourhood(svc({ name: 'obs-platform', stack: stack() })).nodes.some((n) => n.name === 'Parts unknown')).toBe(false);
    expect(holds(sc)).toEqual([]);
  });
  it('empty slot draws a dashed socket', () => {
    // the server says a head with an empty need needs attention (its Worst)
    const sc = neighbourhood(svc({ stack: stack({ heads: [hd(cfg('obs', 'Telemetry store'), [cfg('db')], 'warn', '1 part, all Ready')], empty: [{ configuration: 'obs', path: 'storage', offering: 'bucket', existing: [] }] }) }), { far: true });
    const sock = sc.nodes.find((n) => n.name === 'needs a bucket')!;
    // drawn as unknown (dashed, faded), in the page's own words: nothing fills it yet
    expect(sock).toMatchObject({ state: 'unknown', stw: 'Empty: nothing fills it yet', glyph: '○', href: null });
    const h = sc.nodes.find((n) => n.name === 'Telemetry store')!;
    expect(sc.edges.find((e) => e.ids === `${h.id} ${sock.id}`)).toBeTruthy();
    expect(h.state).toBe('attention');
    expect(holds(sc)).toEqual([]);
    // folded, no socket is drawn and the head says it needs attention
    expect(neighbourhood(svc({ stack: stack({ empty: [{ configuration: 'obs', path: 'storage', offering: 'bucket', existing: [] }] }) })).nodes.some((n) => n.name === 'needs a bucket')).toBe(false);
  });
  it('sheet lists only providers of the slot offering', () => {
    const sc = neighbourhood(svc({ name: 'obs-platform', stack: stack({ empty: [{ configuration: 'obs', path: 'storage', offering: 'bucket', existing: ['telemetry', 'archive'] }] }) }), { far: true });
    const sock = sc.nodes.find((n) => n.name === 'needs a bucket')!;
    expect(sock.act).toBe('Select to fill it');
    const sheet = sc.more![sock.more!];
    expect(sheet.title).toBe("Fill obs' storage: it needs a bucket");
    // Create new first, then exactly the bucket configurations the data names: no part of another offering is offered
    expect(sheet.items.map((x) => x.name)).toEqual(['Create new', 'Use telemetry', 'Use archive']);
    expect(sheet.items[0].href).toBe('#/services/obs-platform?edit=1&add=bucket');
    expect(sheet.items[1].href).toBe('#/services/obs-platform?edit=1&focus=obs&field=storage&set=telemetry');
    expect(sheet.items.some((x) => /db|store|route/.test(x.name))).toBe(false);
    // nothing else of that offering: Create new alone
    const none = neighbourhood(svc({ stack: stack({ empty: [{ configuration: 'obs', path: 'storage', offering: 'bucket', existing: [] }] }) }), { far: true });
    expect(none.more![none.nodes.find((n) => n.name === 'needs a bucket')!.more!].items.map((x) => x.name)).toEqual(['Create new']);
  });
  it('shared part draws edges to both heads', () => {
    const st = stack({ heads: [hd(cfg('obs', 'Telemetry store'), [cfg('db')], 'ok', '1 part, all Ready'), hd(cfg('search', 'Search index'), [])], shared: [{ ...cfg('backups'), heads: ['obs', 'search'] }] });
    const sc = neighbourhood(svc({ stack: st }));
    const id = (n: string) => sc.nodes.find((x) => x.name === n)!.id;
    const a = sc.edges.find((e) => e.ids === `${id('Telemetry store')} ${id('backups')}`)!, b = sc.edges.find((e) => e.ids === `${id('Search index')} ${id('backups')}`)!;
    expect(a.label).toBe('shared by obs and search');
    expect(b.label).toBe('shared by obs and search');
    expect([a.hover, b.hover].filter(Boolean)).toHaveLength(1); // said once, the second on hover
    expect(holds(sc)).toEqual([]);
  });
  it('holds a stack of many parts and long names, the rest one More parts away', () => {
    const long = 'a-very-long-configuration-name-that-a-person-typed';
    const st = stack({ heads: [hd(cfg('obs', 'A telemetry store with a very long title from its schema'), Array.from({ length: 40 }, (_, i) => cfg(`${long}-${i}`)), 'ok', '40 parts, all Ready')] });
    const sc = neighbourhood(svc({ stack: st }), { far: true });
    expect(holds(sc)).toEqual([]);
    expect(Object.values(sc.more!).find((x) => x.title === 'More parts')!.items).toHaveLength(29);
  });
});

describe('IsoStage', () => {
  const sc = () => build('nested-ladder', fx['nested-ladder']);
  it('opens the Legend, scrolls it without zooming the scene and closes it with Escape', () => {
    const host = stage(sc);
    const btn = host.querySelector<HTMLButtonElement>('[data-iso-leg]')!;
    btn.click(); flushSync();
    const leg = host.querySelector('.iso-leg')!;
    expect(btn.getAttribute('aria-expanded')).toBe('true');
    // R5-23 (RC40): the legend explains the kinds the scene draws, each once, and nothing it does not draw
    expect(leg.querySelectorAll('ul.kinds > li[data-leg]').length).toBe(new Set(sc().nodes.map((n) => n.kind)).size);
    // cold test 3 M19: it is the Legend, and each relation draws the line the scene draws for it
    expect(btn.textContent).toBe('Legend');
    expect(leg.querySelector('h2')!.textContent).toBe('Legend');
    expect([...leg.querySelectorAll('.edges .iso-e')].every((e) => e.querySelector('svg path.flw'))).toBe(true);
    expect(!!leg.querySelector('.edges .iso-e.draft'), 'not published yet has its own line when one is drawn').toBe(sc().edges.some((e) => e.cls.split(' ').includes('draft')));
    const before = host.querySelector('.vp')!.getAttribute('transform');
    const w = new WheelEvent('wheel', { deltaY: -120, bubbles: true, cancelable: true }); leg.dispatchEvent(w); flushSync();
    expect(w.defaultPrevented).toBe(false);
    expect(host.querySelector('.vp')!.getAttribute('transform')).toBe(before);
    leg.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); flushSync();
    expect(host.querySelector('.iso-leg')).toBeNull();
  });
  it('cold test 8 B1: leaves the wheel to the page until the person is in the drawing, and zooming out never climbs', () => {
    const onUp = vi.fn();
    const host = stage(sc, { crumb: 'x', up: 'Home', onUp });
    const vp = () => host.querySelector('.vp')!.getAttribute('transform');
    const st = host.querySelector<HTMLElement>('.iso-stage')!, before = vp();
    const w = new WheelEvent('wheel', { deltaY: 120, bubbles: true, cancelable: true }); st.dispatchEvent(w); flushSync();
    expect(w.defaultPrevented, 'the page scrolls').toBe(false);
    expect(vp()).toBe(before);
    st.focus();
    for (let i = 0; i < 40; i++) host.querySelector<HTMLButtonElement>('[data-z="0.8"]')!.click();
    const w2 = new WheelEvent('wheel', { deltaY: 120, bubbles: true, cancelable: true }); st.dispatchEvent(w2); flushSync();
    expect(w2.defaultPrevented, 'in the drawing the wheel zooms').toBe(true);
    expect(onUp, 'zooming out stops at the floor').not.toHaveBeenCalled();
  });
  it('Fit is offered only off the frame: a drawing already whole has nothing to fit', () => {
    const host = stage(sc);
    const fit = () => host.querySelector<HTMLButtonElement>('[data-z="0"]');
    expect(fit()).toBeNull();
    host.querySelector<HTMLButtonElement>('[data-z="1.25"]')!.click(); flushSync();
    fit()!.click(); flushSync();
    expect([fit(), host.querySelector('.vp')!.getAttribute('transform')]).toEqual([null, expect.stringContaining('scale(1.000)')]);
  });
  it('zooms with the buttons and opens a model page on Enter', () => {
    const host = stage(sc);
    host.querySelector<HTMLButtonElement>('[data-z="1.25"]')!.click(); flushSync();
    expect(host.querySelector('.vp')!.getAttribute('transform')).toContain('scale(1.250)');
    const n = host.querySelector<SVGElement>('.iso-n[role=link]')!;
    n.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); flushSync();
    expect(location.hash).toBe('#/build');
  });
  it('opens what a "+N more" model holds in the side panel and closes it with Escape', async () => {
    const consumers = Array.from({ length: 40 }, (_, i) => ({ name: `c-${i}`, state: 'ok', domain: 'd' }));
    serveFacts({ 'service.callers': { total: 40, known: true, rows: consumers.map(rowOf), unit: 'caller' } });
    neighbourhood(svc({ consumers })); await settle();
    const host = stage(() => neighbourhood(svc({ consumers })));
    const agg = [...host.querySelectorAll<SVGElement>('.iso-n')].find((g) => /\+25 more/.test(g.getAttribute('aria-label') ?? ''))!;
    expect(agg.getAttribute('role')).toBe('button');
    agg.dispatchEvent(new MouseEvent('click', { bubbles: true })); flushSync();
    const side = host.querySelector('.iso-side')!;
    expect(side.querySelector('h2')!.textContent).toBe('25 more callers');
    expect([...side.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toContain('#/services/c-39');
    side.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); flushSync();
    expect(host.querySelector('.iso-side')).toBeNull();
  });
  it('offers one more hop only where the scene can draw it, and redraws with it', () => {
    const seen: boolean[] = [];
    const host = stage((o) => { seen.push(o.far); return { ...build('nested-ladder', fx['nested-ladder']), far: true }; });
    const b = host.querySelector<HTMLButtonElement>('[data-iso-far]')!;
    expect(b.textContent).toBe('Show one more hop');
    b.click(); flushSync();
    expect(seen.at(-1)).toBe(true);
    expect(host.querySelector('[data-iso-far]')!.getAttribute('aria-pressed')).toBe('true');
    expect(stage(() => build('nested-ladder', fx['nested-ladder'])).querySelector('[data-iso-far]')).toBeNull();
  });
  it('leaves Details for the map on Escape and from the crumb', () => {
    let up = 0; const host = stage(sc, { crumb: 'checkout', level: 3, onUp: () => up++ });
    host.querySelector<HTMLButtonElement>('[data-iso-up]')!.click();
    host.querySelector('.iso-stage')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(up).toBe(2);
    expect(host.querySelector('[data-iso-lv="3"]')!.getAttribute('aria-current')).toBe('step');
  });
  it('never leaves the scene on a wheel, and an embedded one leaves the wheel to the page until clicked into (cold test 8 B1)', () => {
    let up = 0; const host = stage(sc, { crumb: 'checkout', level: 3, onUp: () => up++ });
    const st = host.querySelector<HTMLElement>('.iso-stage')!;
    const wheel = () => { const w = new WheelEvent('wheel', { deltaY: 600, bubbles: true, cancelable: true }); st.dispatchEvent(w); flushSync(); return w; };
    expect(wheel().defaultPrevented, 'the page scrolls').toBe(false);
    st.focus();
    vi.useFakeTimers();
    for (let i = 0; i < 40; i++) { expect(wheel().defaultPrevented, 'clicked into, it zooms').toBe(true); vi.advanceTimersByTime(50); }
    vi.useRealTimers();
    expect(up, 'zooming out stops at the top level').toBe(0);
  });
});

// a platform's engraved name never sits where a platform in front of it draws over it (cold test 3, M12: "prod" over
// "NO DOMAIN" on the service page)
describe('labels at a minimum size (cold test 3, M12)', () => {
  const sc = (): Scene => ({ label: 't', plats: [{ x: -1.5, y: -1.5, w: 10, d: 3, label: 'payments' }], edges: [{ a: [0, 0], b: [7, 0], label: 'accepts ^1.0.0', cls: 'calls' }],
    nodes: [{ kind: 'service', name: 'payments-router', x: 0, y: 0, state: 'ok' }, { kind: 'service', name: 'payments-worker', x: 3.5, y: 0, state: 'ok' }, { kind: 'service', name: 'ledger', x: 7, y: 0, state: 'ok' }] });
  it('draws every label larger by the factor asked, and lays it out at that size', () => {
    const one = scene(sc()), big = scene(sc(), 1.5);
    const pl = big.nodes.find((n) => n.n.name === 'ledger')!.plate!;
    expect(pl.tf).toMatch(/ scale\(1\.5\)$/);
    expect(one.nodes.find((n) => n.n.name === 'ledger')!.plate!.tf).not.toMatch(/scale/);
    expect(big.edges[0].lb!.tf, 'a line label too').toMatch(/^matrix\(1\.5,0,0,1\.5,/);
    expect(big.signs[0].tf, 'a signpost too').toMatch(/ scale\(1\.5\)$/);
  });
  it('moves or hides a label that would touch another at the larger size, never overlaps it', () => {
    const one = scene(sc()), big = scene(sc(), 1.8);
    const shown = (L: ReturnType<typeof scene>) => L.nodes.filter((n) => n.plate && !n.plate.cls.includes('hide')).length;
    expect(shown(one)).toBe(3);
    // feedback 7: a plate a model would cover moves off it with a leader line, or waits for hover when no spot is free
    expect(big.nodes.filter((n) => n.plate && (n.plate.ld || n.plate.cls.includes('hide'))).length).toBeGreaterThan(0);
    const labels = big.occ.filter((o) => !o.id);
    for (const a of labels) for (const b of big.occ) if (a !== b && sat(a.q, b.q)) throw new Error('a label overlaps');
  });
  it('cold test 5 C15: an edit mode drawing (keep) draws every name, moved off what it would touch', () => {
    const crowd = (): Scene => ({ label: 't', plats: [], edges: [], keep: true, nodes: [0, 1, 2, 3].map((i) => ({ kind: 'service', name: `svc-${i}`, state: 'ok' as const, x: i * 0.6, y: 0 })) });
    const L = scene(crowd());
    expect(L.nodes.filter((n) => !n.plate || n.plate.cls.includes('hide')), 'every name drawn').toEqual([]);
    expect(scene({ ...crowd(), keep: false }).nodes.some((n) => n.plate?.cls.includes('hide') || n.plate?.ld), 'elsewhere a crowded name moves off with a leader line or waits for hover').toBe(true);
    // cold test 17 M2: and for each name it draws, so a conduit's hit area never takes a click on a block's name
    expect(L.cut.match(/M/g)!.length, 'the hit areas\' clip holds a hole for each model, its ring and its plate').toBe(1 + 3 * 4);
  });
});

// feedback 9: a group is a district on the ground, its name on a signpost; feedback 7: no volume hides a label
describe('districts, steps and their signposts', () => {
  const L = () => scene({ label: 't', nodes: [{ kind: 'service', name: 'api', state: 'ok', x: 1.5, y: 1.5 }], edges: [], plats: [{ x: 0, y: 0, w: 6, d: 3, label: 'no domain', count: 1 }, { x: 0, y: 3, w: 6, d: 3, h: 0.5, label: 'prod', chip: 'v1.2.0' }] });
  it('draws a district flat (one face, no height) before every step, and a step as a box', () => {
    const [d, st] = L().plats;
    expect(d.cls).toMatch(/\bdistrict d0\b/);
    expect(d.faces, 'a flat patch hides nothing').toHaveLength(1);
    expect(st.cls).not.toMatch(/district/);
    expect(st.faces).toHaveLength(3);
  });
  it('names each on a signpost with its chip, never engraved on a face, and gives it the box it zooms to', () => {
    const g = L().signs;
    // one figure, one place (2026-12-29): a district's signpost names it, never counts it; a step's chip (its version) stays
    expect(g.map((x) => [x.text, x.chip?.text])).toEqual([['no domain', undefined], ['prod', 'v1.2.0']]);
    for (const x of g) { expect(x.title).toMatch(/^Zoom to /); expect(x.title, 'the name holds every word the plate shows').toContain(`${x.text} ${x.chip?.text ?? ''}`.trim()); expect(x.zb[2]).toBeGreaterThan(0); expect(x.zb[3]).toBeGreaterThan(0); }
  });
  it('tints a district inside a district stronger', () => {
    const P = scene({ label: 't', nodes: [], edges: [], plats: [{ x: 0, y: 0, w: 10, d: 10, label: 'outer' }, { x: 1, y: 1, w: 4, d: 4, label: 'inner' }] }).plats;
    expect(P.map((p) => p.cls.match(/d\d/)![0])).toEqual(['d0', 'd1']);
  });
  it('moves a plate a model in front would cover, with a leader line back to its model', () => {
    const S = scene({ label: 't', plats: [], edges: [], nodes: [{ kind: 'service', name: 'behind', state: 'ok', x: 0, y: 0 }, { kind: 'service', name: 'in-front', state: 'ok', x: 0.7, y: 0.7 }] });
    const moved = S.nodes.filter((n) => n.plate?.ld);
    expect(moved.length, 'one plate moved off the other model').toBeGreaterThan(0);
    expect(moved.every((n) => !n.plate!.cls.includes('hide'))).toBe(true);
  });
  it('zooms the camera to a district when its signpost is pressed', () => {
    const host = stage(() => ({ label: 't', nodes: [{ kind: 'service', name: 'api', state: 'ok', x: 1.5, y: 1.5 }], edges: [], plats: [{ x: 0, y: 0, w: 6, d: 3, label: 'payments', count: 1 }, { x: 20, y: 0, w: 6, d: 3, label: 'far away' }] }));
    const vp = () => host.querySelector('svg.iso-svg .vp')!.getAttribute('transform');
    const before = vp();
    const sign = host.querySelector<SVGGElement>('.iso-sign[data-zoom]')!;
    expect(sign.getAttribute('role')).toBe('button');
    expect(sign.getAttribute('aria-label'), 'its name carries the chip it shows (axe label-content-name-mismatch)').toBe('Zoom to payments');
    sign.dispatchEvent(new MouseEvent('click', { bubbles: true })); flushSync();
    expect(vp()).not.toBe(before);
  });
});

// a long model name wraps to a two-line plate instead of an ellipsis (#600 M15r)
describe('plateLines', () => {
  it('breaks a long name after a separator, keeps a short one whole and cuts only past two lines', () => {
    expect(plateLines('orders')).toEqual(['orders']);
    expect(plateLines('payments-api-gateway-long-name')).toEqual(['payments-api-gateway-', 'long-name']);
    // RC39 (V39a): one long token stands whole on its line, never broken mid-string
    expect(plateLines('abcdefghijklmnopqrstuvwxyz')).toEqual(['abcdefghijklmnopqrstuvwxyz']);
    expect(plateLines('a-' + 'x'.repeat(60))).toEqual(['a-', 'x'.repeat(60)]);
    expect(plateLines('edge-cluster/staging-eu-west-1-fee-calculator-v2')[1]).toMatch(/…$/);
    const L = scene({ label: 't', plats: [], edges: [], nodes: [{ kind: 'service', name: 'payments-api-gateway-long-name', state: 'ok', x: 0, y: 0 }] });
    expect(L.nodes[0].plate).toMatchObject({ text: 'payments-api-gateway-', text2: 'long-name', ph: 32 });
    expect(L.nodes[0].aria).not.toMatch(/full name/);
  });
});

// #452 Lane M: the canvas of Build is this same scene in its edit mode. A model drags along the ground (whole cells), its
// port draws a connection onto another model, a key on a model or a connection goes to the page, and no second block
// renderer exists.
describe('the edit mode of the shared scene', () => {
  const two = (): Scene => ({ label: 'Room', plats: [], nodes: [{ key: 'a', kind: 'service', name: 'a', state: 'ok', x: 0, y: 0 }, { key: 'b', kind: 'offering-database', name: 'b', state: 'unknown', x: 3, y: 0 }], edges: [{ key: 'e1', aria: 'Connection: a claims b', cls: 'consumes', ids: '0 1', path: [[0, 0], [3, 0]] }] });
  it('moves, connects, takes keys and drops, and draws nothing of it without edit', () => {
    const got: string[] = [];
    const edit = { move: (n: INode, x: number, y: number, done: boolean) => got.push(`move ${n.key} ${x},${y} ${done}`), connect: (a: INode, b: INode) => got.push(`connect ${a.key} ${b.key}`), key: (e: KeyboardEvent, n: INode) => (got.push(`key ${n.key} ${e.key}`), true), edge: (k: string, e?: KeyboardEvent) => (got.push(`edge ${k} ${e?.key ?? 'click'}`), true), drop: (_e: DragEvent, at: INode | null) => got.push(`drop ${at?.key ?? 'ground'}`) };
    const host = stage(two, { edit });
    const [a, b] = [...host.querySelectorAll<SVGGElement>('.iso-n[data-key]')];
    expect([a.dataset.name, b.dataset.name]).toEqual(['a', 'b']);
    const ptr = (t: EventTarget, type: string, x: number, y: number) => t.dispatchEvent(new PointerEvent(type, { bubbles: true, clientX: x, clientY: y, button: 0 }));
    // a body drag: moves while it goes and once more when it lands
    ptr(a.querySelector('use')!, 'pointerdown', 10, 10); ptr(window, 'pointermove', 10, 60); ptr(window, 'pointerup', 10, 60);
    expect(got.filter((g) => g.startsWith('move a')).at(-1), 'it lands where it was dragged').toBe('move a 2,2 true');
    // r4 B5: a body dropped onto another model connects them and goes back where it was
    const realAll = document.elementsFromPoint; document.elementsFromPoint = () => [a.querySelector('use')!, b.querySelector('use')!];
    got.length = 0; ptr(a.querySelector('use')!, 'pointerdown', 10, 10); ptr(window, 'pointermove', 10, 60); ptr(window, 'pointerup', 10, 60); document.elementsFromPoint = realAll;
    expect(got.at(-2), 'back where it was').toMatch(/^move a -?\d+,-?\d+ true$/);
    expect(got.at(-1)).toBe('connect a b');
    expect(got.at(-2)).not.toBe('move a 2,2 true');
    // a port drag onto another model connects them
    const real = document.elementFromPoint; document.elementFromPoint = () => b.querySelector('use');
    ptr(a.querySelector('.iso-port')!, 'pointerdown', 10, 10); expect(host.querySelector('.iso-ghost')).toBeNull(); flushSync(); expect(host.querySelector('.iso-ghost')).not.toBeNull();
    ptr(window, 'pointerup', 50, 10); document.elementFromPoint = real;
    expect(got).toContain('connect a b');
    a.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
    const e = host.querySelector<SVGGElement>('.iso-e[data-key="e1"]')!;
    expect(e.getAttribute('aria-label')).toBe('Connection: a claims b');
    e.dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', bubbles: true }));
    expect(got).toEqual(expect.arrayContaining(['key a ArrowRight', 'edge e1 Delete']));
    const d = new Event('drop', { bubbles: true }) as DragEvent; b.dispatchEvent(d);
    expect(got).toContain('drop b');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    const ro = stage(two);
    expect(ro.querySelector('.iso-port'), 'no port without edit').toBeNull();
    expect(ro.querySelector('.iso-e[data-key]')?.getAttribute('tabindex')).toBe('0');
  });

  it('cold test 8: lights the platform a drag would land on, and only while nothing else is under it', () => {
    // a palette item lights the platform under the pointer; a box held on the ground lights only the surface the scene
    // marks as where a drop moves it (IPlat drop), never its own surface grown under it (the surface adapts, 2026-12-20)
    let drop = false;
    const withPlat = (): Scene => ({ ...two(), plats: [{ x: -1, y: -1, w: 6, d: 3, label: 'what it uses', drop }] });
    const host = stage(withPlat, { edit: { move: () => {}, connect: () => {}, drop: () => {} } });
    const plat = () => host.querySelector<SVGGElement>('[data-pi="0"]')!, [a] = [...host.querySelectorAll<SVGGElement>('.iso-n[data-key]')];
    const realAll = document.elementsFromPoint; document.elementsFromPoint = () => [plat().querySelector('path, polygon')!];
    host.querySelector('.iso-stage')!.dispatchEvent(new Event('dragover', { bubbles: true, cancelable: true })); flushSync();
    expect(plat().classList.contains('drop'), 'a palette item over the platform').toBe(true);
    host.querySelector('.iso-stage')!.dispatchEvent(new Event('drop', { bubbles: true, cancelable: true })); flushSync();
    expect(plat().classList.contains('drop')).toBe(false);
    const ptr = (t: EventTarget, type: string, x: number, y: number) => t.dispatchEvent(new PointerEvent(type, { bubbles: true, clientX: x, clientY: y, button: 0 }));
    ptr(a.querySelector('use')!, 'pointerdown', 10, 10); ptr(window, 'pointermove', 10, 60); flushSync();
    expect(plat().classList.contains('drop'), 'a box held over a surface the scene does not mark').toBe(false);
    ptr(window, 'pointerup', 10, 60); flushSync(); document.elementsFromPoint = realAll;
    host.remove(); drop = true;
    const lit = stage(withPlat, { edit: { move: () => {}, connect: () => {}, drop: () => {} } });
    expect(lit.querySelector('[data-pi="0"]')!.classList.contains('drop'), 'the surface the scene marks').toBe(true);
  });
  it('is the only block renderer: the canvas route draws through IsoStage and no other file draws the models', () => {
    const src = import.meta.glob('../**/*.svelte', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>;
    const canvas = src['../views/arrives/ServiceBuilder.svelte'];
    expect(canvas, 'the service builder').toBeTruthy();
    expect(canvas).toMatch(/import IsoStage from '\.\.\/\.\.\/iso\/IsoStage\.svelte'/);
    expect(canvas, 'no drawing of its own').not.toMatch(/<svg|<rect|<circle|<path/);
    const drawers = Object.entries(src).filter(([, s]) => /iso-m-|M\[[^\]]+\]\[3\]\(\)/.test(s)).map(([f]) => f).sort();
    expect(drawers, 'only the shared scene draws a model').toEqual(['./IsoDefs.svelte', './IsoMini.svelte', './IsoStage.svelte']);
  });
});

describe('the builder\'s drawing (cold test 2 C6)', () => {
  it('a hover label shows at a free spot along its line, never over a model or its plate', () => {
    const nodes: INode[] = [{ kind: 'service', name: 'a', x: 0, y: 0, state: 'ok' }, { kind: 'service', name: 'b', x: 12, y: 0, state: 'ok' }, { kind: 'service', name: 'payments-worker-in-the-middle', x: 6, y: 0, state: 'ok' }];
    const L = scene({ nodes, plats: [], edges: [{ cls: 'calls', ids: '0 1', a: [0, 0], b: [12, 0], label: 'is attached to', hover: true }], label: 't' });
    const lb = L.edges[0].lb!, mid = L.nodes.find((n) => n.n.name.startsWith('payments'))!, pl = mid.plate!;
    const xy = (tf: string) => /translate\(([-\d.]+),([-\d.]+)\)/.exec(tf)!.slice(1).map(Number);
    const hit = (x: number, y: number, w: number, h: number) => lb.x < x + w && x < lb.x + lb.w && lb.y < y + h && y < lb.y + 17;
    const [px, py] = xy(pl.tf), [sx, sy] = xy(mid.tf);
    expect(hit(px, py, +pl.w, pl.ph), 'clear of the plate').toBe(false);
    expect(hit(sx - 17, sy - 34, 34, 45), 'clear of the model').toBe(false);
    expect(lb.hide, 'still shown only on hover').toBe(true);
  });
  it('a connection takes a wide invisible hit area, so a thin line can be selected', () => {
    const host = stage(() => ({ nodes: [{ kind: 'service', name: 'a', x: 0, y: 0, state: 'ok' }, { kind: 'service', name: 'b', x: 4, y: 0, state: 'ok' }], plats: [], edges: [{ key: 'e1', aria: 'a calls b', cls: 'calls', ids: '0 1', a: [0, 0], b: [4, 0] }], label: 't' }), { edit: { move: () => {}, edge: () => true } });
    expect(host.querySelector('.iso-e[data-key="e1"] path.hit')).not.toBeNull();
  });
  it('keeps the camera while the new drawing still fits the view', () => {
    expect(fits([0, 0, 100, 100], [10, 10, 50, 50])).toBe(true);
    expect(fits([0, 0, 100, 100], [10, 10, 95, 50])).toBe(false);
  });
  // cold test 3 C11 and the x1000 stress: the edit mode's camera, for a stage of 400 x 500 px
  it('an edit that outgrows the camera zooms out no further than the floor, and never zooms in', () => {
    // framed at 1 px per unit; the scene doubles: the floor holds and the camera moves
    expect(scaleIn(400, 500, grown(400, 500, [0, 0, 400, 500], [0, 0, 800, 1000])!)).toBeCloseTo(EDIT_MIN);
    // a scene that still reads above the floor is framed whole
    expect(grown(400, 500, [0, 0, 400, 500], [0, 0, 420, 520])).toBeNull();
    // a scope framed whole on entry under the floor keeps its scale on an edit, never jumps in to the floor
    expect(scaleIn(400, 500, grown(400, 500, [0, 0, 800, 1000], [0, 0, 900, 1100])!)).toBeCloseTo(0.5);
  });
  it('a stage that shrinks keeps a scene shown whole in view, and returns to its scale when it grows back', () => {
    const scene = [0, 0, 800, 600];
    // framed at 0.5 in 400 x 500, the stage narrows to 200 x 500: everything still shows, at 0.25
    const narrow = resized(200, 500, [0, -200, 800, 1000], scene, 0.5);
    expect(fits(narrow, scene)).toBe(true);
    expect(scaleIn(200, 500, narrow)).toBeCloseTo(0.25);
    // wide again: back to the scale it was framed at
    expect(scaleIn(400, 500, resized(400, 500, narrow, scene, 0.5))).toBeCloseTo(0.5);
    // a status line wraps under a scene with room to spare: the scale holds
    expect(scaleIn(400, 460, resized(400, 460, [0, -200, 800, 1000], scene, 0.5))).toBeCloseTo(0.5);
    // a camera that shows part of the scene (an edit past the floor) keeps its scale whatever the stage does
    expect(scaleIn(200, 500, resized(200, 500, [0, 0, 400, 500], [0, 0, 900, 900], 1))).toBeCloseTo(1);
  });
});

describe('kindOfOffering (#600 M16 phase 13c)', () => {
  it('gives every starter catalog offering its own model from its interface family, and a neutral block to a kind with none', () => {
    // name and family, as catalog/starter/interfaces/*/pacto.yaml declare them
    const starter: [string, string, string][] = [['postgresql', 'relational', 'offering-database'], ['cache', 'keyValue', 'offering-cache'], ['queue', 'queue', 'offering-queue'], ['bucket', 'object', 'offering-bucket'], ['certificate', 'certificate', 'offering-certificate'], ['dns-record', 'dns', 'offering-dns'], ['http-route', 'route', 'offering-route'], ['oidc-auth', 'authentication', 'offering-identity'], ['secrets-store', 'secrets', 'offering-secrets'], ['observability', 'telemetry', 'offering-observability'], ['backup', 'backup', 'offering-backup'], ['agent-sandbox', 'agent', 'offering-sandbox'], ['vcluster', 'cluster', 'offering-cluster'], ['model', 'model', 'offering-model'], ['pacto', 'controlPlane', 'offering']];
    for (const [n, fam, k] of starter) { expect(kindOfOffering(n, fam), n).toBe(k); expect(kindOfOffering(n), `${n} by its name alone`).toBe(k); }
    expect(kindOfOffering('api-gateway')).toBe('offering-gateway');
    expect(kindOfOffering('orders-db', 'relational'), 'the family wins over a name that says nothing').toBe('offering-database');
    expect(kindOfOffering('preview-env')).toBe('environment-offering');
    expect(kindOfOffering('something-else')).toBe('offering');
    // a whole word, never a fragment: 'author' is no auth, an agent that is no sandbox family is no sandbox
    expect(kindOfOffering('author-api')).toBe('offering');
    expect(kindOfOffering('pay-agent')).toBe('offering');
    expect(kindOfOffering('objectstore'), 'the demo platform\'s own object store').toBe('offering-bucket');
    expect(kindOfOffering('certmanager')).toBe('offering');
    // the interface family decides before the name
    expect(kindOfOffering('redis-backup', 'backup')).toBe('offering-backup');
    expect(kindOfOffering('pay-agent', 'agent')).toBe('offering-sandbox');
    expect(kindOfOffering('orders-db', 'unknownFamily'), 'an unknown family falls back to the name').toBe('offering-database');
    for (const k of new Set(starter.map((x) => x[2]).concat('offering-gateway', 'golden-path-http', 'golden-path-worker', 'golden-path-agent'))) expect(M[k]?.[3]().length, `${k} is drawn`).toBeGreaterThan(2);
  });
});

// Visual direction A: every drawing shades a model by its kind (and the fleet's neighbourhood by its state), from the
// k-* and s-* tokens, and a label is measured again once a web font arrives.
describe('kind shading and the font re-layout', () => {
  const css = (f: string) => readFileSync(`${process.cwd()}/src/app/styles/${f}`, 'utf8');
  it('names a face set for each kind, and every face set has its rule and its tokens', () => {
    expect([kindCls('service'), kindCls('offering-database'), kindCls('external'), kindCls('policy'), kindCls('stage'), kindCls('offering-dns')]).toEqual([' k-svc', ' k-db', ' k-edge ext', ' k-att', ' k-ground', '']);
    const iso = css('iso.css'), tokens = css('tokens.css');
    for (const f of new Set(Object.keys(M).map((k) => /k-(\w+)/.exec(kindCls(k))?.[1]).filter(Boolean))) {
      expect(iso, `.iso-n.k-${f}`).toContain(`.iso-n.k-${f} { --iso-top: var(--k-${f}-t); --iso-l: var(--k-${f}-l); --iso-r: var(--k-${f}-r); }`);
      for (const side of ['t', 'l', 'r']) expect(tokens, `--k-${f}-${side}`).toMatch(new RegExp(`--k-${f}-${side}:`));
    }
    for (const s of ['ok', 'attention', 'breaking', 'unknown']) expect(iso, `state ${s}`).toMatch(new RegExp(`\\.by-state [^{]*\\.iso-n\\.s-${s} \\{`));
    // the marked faces resolve on the model, so its faces and its --k reach them (they once resolved on :root)
    expect(iso).toMatch(/^\.iso-n \{ --iso-qta: [^}]*--iso-qla: [^}]*--iso-qra: /m);
  });
  it('gives the scene, the Legend and a card the same kind class', () => {
    const L = scene({ label: 't', plats: [], edges: [], nodes: [{ kind: 'offering-database', name: 'db', state: 'ok', x: 0, y: 0 }, { kind: 'external', name: 'x', state: 'ok', x: 3, y: 0 }] });
    expect(L.nodes.map((n) => n.cls)).toEqual(['iso-n s-ok k-db', 'iso-n s-ok k-edge ext']);
    const host = document.createElement('div'); document.body.append(host);
    const a = mount(IsoModel, { target: host, props: { kind: 'offering-cache' } }), b = mount(IsoMini, { target: host, props: { kind: 'service', st: 'breaking' } });
    expect([...host.querySelectorAll('svg > g')].map((g) => g.getAttribute('class'))).toEqual(['iso-n k-cache', 'iso-n s-breaking k-svc']);
    unmount(a); unmount(b);
  });
  it('measures every label again once a web font arrives', () => {
    const fonts = new EventTarget(); Object.defineProperty(document, 'fonts', { value: fonts, configurable: true });
    const was = measure.width;
    try {
      const host = stage(() => ({ label: 't', plats: [], edges: [], nodes: [{ kind: 'service', name: 'checkout', state: 'ok', x: 0, y: 0 }] }));
      const w = () => Number(host.querySelector('.iso-n .pl rect')!.getAttribute('width'));
      const before = w();
      measure.width = (t: string) => t.length * 9;
      fonts.dispatchEvent(new Event('loadingdone')); flushSync();
      expect(w(), 'the plate takes the new face\'s width').toBe(8 * 9 + 18);
      expect(before).not.toBe(w());
    } finally { measure.width = was; delete (document as { fonts?: unknown }).fonts; }
  });
});

// the stage's own layout variables never reuse a palette name: --iso-top is the top face's colour, so a length set under
// that name on the stage turned every top face in it unfilled
describe('IsoStage layout variables', () => {
  it('sets none of the iso palette variables', async () => {
    const { readFileSync } = await import('node:fs');
    const { join } = await import('node:path');
    const css = readFileSync(join(__dirname, '..', 'styles', 'tokens.css'), 'utf8');
    const palette = [...css.matchAll(/(--iso-[a-z-]+):\s*#/g)].map((m) => m[1]);
    const stage = readFileSync(join(__dirname, 'IsoStage.svelte'), 'utf8');
    expect(palette.length).toBeGreaterThan(0);
    expect(palette.filter((v) => stage.includes(`${v}:`))).toEqual([]);
  });
});

describe('cold test 12 m2: a page names its own mark', () => {
  it('a glyph speaks over the state\'s, and an empty one shows none, so a "?" never stands for something known', () => {
    const sc = (glyph?: string): Scene => ({ label: 'x', plats: [], edges: [], nodes: [{ kind: 'service', name: 'a', state: 'unknown', x: 0, y: 0, ...(glyph === undefined ? {} : { glyph }) }] });
    expect(scene(sc()).nodes[0].plate?.g).toBe('?');
    expect(scene(sc('⧗')).nodes[0].plate?.g).toBe('⧗');
    expect(scene(sc('')).nodes[0].plate?.g).toBe('');
  });
});

// cold test 13 M1 (round 12 edge routing around labels): a connection label never sits under a model's name plate; with no
// free spot on its conduit it stands just above or below it
describe('connection labels clear the name plates (cold test 13 M1)', () => {
  const box = (tf: string, w: number, h: number) => { const m = /translate\(([-\d.]+),([-\d.]+)\)/.exec(tf)!; return [+m[1], +m[2], +m[1] + w, +m[2] + h]; };
  const meets = (a: number[], b: number[]) => a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3];
  it('places every label clear of every shown plate, the builder\'s hover labels included', () => {
    for (const gap of [1.2, 1.6, 2, 2.4]) for (const [dx, dy] of [[1, 1], [1, 0], [0, 1], [1, -1]]) for (const o of [0.2, 0.4, 0.6, 0.8, 1]) {
      const L = scene({ label: 't', plats: [], keep: true, edges: [{ a: [0, 0], b: [gap * dx, gap * dy], label: 'is attached to', cls: 'calls', key: 'e', hover: true }],
        nodes: [{ kind: 'database', name: 'postgresql', kl: 'not published', x: 0, y: 0, state: 'ok' }, { kind: 'certificate', name: 'postgresql-certificate', kl: 'certificate · not published', x: gap * dx, y: gap * dy, state: 'ok' }, { kind: 'service', name: 'payments-webhooks', kl: 'service', x: (gap * dx) / 2 + o, y: (gap * dy) / 2 + o, state: 'ok' }] });
      const plates = L.nodes.filter((n) => n.plate && !n.plate.cls.includes('hide')).map((n) => box(n.plate!.tf, n.plate!.w, n.plate!.ph));
      const lb = L.edges[0].lb!;
      expect(plates.some((p) => meets(p, [lb.x, lb.y, lb.x + lb.w, lb.y + 17])), `gap ${gap} ${dx},${dy} ${o}: the label clears the plates`).toBe(false);
    }
  });
});

describe('cold test 14 M2: the edit camera after a draft change', () => {
  it('keeps the scale while the drawing fits at it, shows it whole inside the stage, and never zooms below the floor', async () => {
    const { editCamera } = await import('./geo.ts');
    const inside = (cam: number[], v: number[]) => fits(cam, v);
    // a publish re-lays the drawing out smaller: the scale stays, the drawing stays whole
    const a = editCamera(1000, 600, [0, 0, 600, 300], 1);
    expect(scaleIn(1000, 600, a)).toBeCloseTo(1);
    expect(inside(a, [0, 0, 600, 300])).toBe(true);
    // a drawing that outgrew the scale: the largest that shows it whole
    const b = editCamera(1000, 600, [-200, 0, 1100, 500], 1);
    expect(inside(b, [-200, 0, 1100, 500])).toBe(true);
    expect(scaleIn(1000, 600, b)).toBeGreaterThanOrEqual(EDIT_MIN);
    // too big for the floor: the floor, never smaller
    expect(scaleIn(1000, 600, editCamera(1000, 600, [0, 0, 3000, 2000], 1))).toBeCloseTo(EDIT_MIN);
    // a scale below the floor that still shows the drawing whole is kept, never a missing camera
    expect(scaleIn(1000, 600, editCamera(1000, 600, [0, 0, 600, 300], 0.5))).toBeCloseTo(0.5);
    // R18-44 / R18-65: a drawing that fits whole at FIT_MIN is never cut at the stage's edge, at any stage size it fits in
    const { FIT_MIN } = await import('./geo.ts');
    for (const [W, H] of [[620, 470], [900, 520], [1000, 600]]) for (const k of [0.82, 0.86, 0.95]) {
      const v = [-37, 12, W / k, H / k], cam = editCamera(W, H, v, 1);
      expect(inside(cam, v), `${W}x${H} at ${k}`).toBe(true);
      expect(scaleIn(W, H, cam)).toBeGreaterThanOrEqual(FIT_MIN - 1e-9);
    }
  });
});

/* ── One drawn object per model entity (maintainer 2026-12-21): a cluster in an environment is one area named on its own
   signpost, the service one object on it, and the caption says what is happening ── */
describe('one drawn object per model entity', () => {
  const cl = (name: string): INode => ({ kind: 'cluster-member', name, state: 'ok' });
  const rung = (env: string, cs: string[]) => ({ env: { kind: 'environment', name: env, state: 'ok' as const }, clusters: cs.map(cl) });
  it('rowsOf keeps a cluster on its row from step to step and folds a step past the cap into its chip', () => {
    const R = rowsOf([rung('dev', ['a', 'b']), rung('test', ['c', 'b']), rung('prod', ['a', 'b', 'c', 'd'])], 3);
    expect(R.rows.map((r) => r.map((c) => c?.name ?? null))).toEqual([['a', 'b'], ['c', 'b'], ['c', 'b', 'a']]);
    expect([R.more, R.n]).toEqual([[0, 0, 1], 3]);
  });
  it('ladderStack draws one area per cluster and step, names each area and stands one object for the service on it', () => {
    const nodes: INode[] = [], plats: IPlat[] = [], edges: IEdge[] = [];
    const svcOn = (env: string, c: string, kind: string): { n: INode; cluster: string } => ({ cluster: c, n: { kind: 'service', name: 'v1', ent: `stand:${env}/${c}`, state: 'ok', sub: `x · ${kind}` } });
    ladderStack({ add: (o) => { o.id = nodes.length; nodes.push(o); return o; }, plats, edges, expanded: true, ladder: { kind: 'service', name: 'svc', state: 'ok' },
      rungs: ['test', 'prod'].map((env) => ({ ...rung(env, ['hub']), stages: [svcOn(env, 'hub', 'Stage')], targets: [svcOn(env, 'hub', 'target w')] })) });
    const areas = plats.filter((p) => p.ent === 'cluster:hub');
    expect(areas.map((p) => p.label)).toEqual(['hub', 'hub']);
    expect(nodes.filter((n) => n.kind === 'cluster-member')).toEqual([]);
    const on = nodes.filter((n) => n.ent?.startsWith('stand:'));
    expect(on.map((n) => n.ent)).toEqual(['stand:test/hub', 'stand:prod/hub']);
    expect(on[0].sub).toBe('x · Stage · target w');
    on.forEach((n, i) => { const a = areas[i]; expect(n.x! > a.x && n.x! < a.x + a.w && n.y! > a.y && n.y! < a.y + a.d && n.z === a.z).toBe(true); });
  });
  const hubSvc = (gates: Record<string, Gate[]>) => {
    const t = (env: string, version: string) => ({ key: `u/${env}/Deployment/payouts`, name: 'payouts', cluster: 'hub-eu-west', ns: env, state: 'ok', comp: 'Compliant', env, version, match: 'exact', findings: 0, first: '' });
    return svc({ name: 'payouts', version: '1.3.0', targets: [t('test', '1.3.0'), t('prod', '1.2.0')] as never,
      dlv: { ladder: { id: 'main', name: 'main', path: ['test', 'prod'] }, steps: Object.keys(gates).length ? [PROD] : [], rows: [{ env: 'test', cluster: 'this cluster', ver: '1.2.0' }, { env: 'prod', cluster: 'this cluster', ver: '1.2.0' }], from: 'stages', why: '' } });
  };
  const gs = [{ type: 'readiness', label: 'readiness', state: 'clear', rule: '', stages: 1 }, { type: 'approval', label: 'approval', state: 'clear', rule: '', stages: 1 }] as never;
  // the step into prod as the server evaluates it (GET /api/delivery/steps): the drawing reads its gates, never the ladder's
  const PROD = { environment: 'prod', gates: [{ type: 'readiness', rule: '', in: true, result: 'pass', platform: true }, { type: 'person', rule: '', in: true, result: 'waiting', platform: true }], counts: { total: 2, platform: 2, in: 2, inPlatform: 2 } } as unknown as StepEvaluation;
  it('merges a Stage that names no cluster with the one cluster its targets run on, and says what happens in one sentence', () => {
    const m = hubSvc({ 'test>prod': gs }); const d = deliveryRungs(m, { targets: m.targets })!;
    expect(d.rungs.map((r) => r.clusters!.map((c) => c.name))).toEqual([['hub-eu-west'], ['hub-eu-west']]);
    expect(d.rungs.map((r) => r.stages!.map((x) => x.n.name))).toEqual([['v1.3.0'], ['v1.2.0']]);
    const first = checksOf(PROD)[0].label;
    expect(d.said).toBe(`payouts runs on cluster hub-eu-west: v1.3.0 in test and v1.2.0 in prod, and the ${first} gate and 1 more stand between test and prod.`);
    const sc = stagesScene({ ...m, state: 'ok' });
    expect(sc.note!.startsWith(d.said)).toBe(true);
    expect(sc.note).not.toMatch(/this cluster/);
    // every drawn object maps to one entity: no entity is two models, no model or area is named twice, and each area of
    // the cluster (one per environment) carries its own name
    const L = scene(sc);
    const ents = L.nodes.map((o) => o.ent);
    expect(new Set(ents).size).toBe(ents.length);
    const names = [...L.nodes.filter((o) => o.plate).map((o) => o.ent), ...L.signs.map((g) => `${g.ent} ${g.area}`)];
    expect(new Set(names).size).toBe(names.length);
    expect(L.signs.filter((g) => g.text === 'hub-eu-west').map((g) => g.ent)).toEqual(['cluster:hub-eu-west', 'cluster:hub-eu-west']);
  });
  it('names each cluster beside the environment when the environments run on different clusters', () => {
    const m = hubSvc({}); m.targets[1] = { ...m.targets[1], cluster: 'eu-prod' }; m.dlv!.rows[1] = { ...m.dlv!.rows[1], cluster: 'eu-prod' };
    expect(deliveryRungs(m)!.said).toBe('payouts runs v1.3.0 in test on hub-eu-west and v1.2.0 in prod on eu-prod.');
  });
  it('focusScene draws an entity a side lists twice once, and one both sides list once with a conduit each way', () => {
    const sc = focusScene({ center: { label: 'pay', tone: 'ok' }, lt: 'Uses', left: [{ label: 'platform', ent: 'dom:platform', sub: '2 dependencies' }, { label: 'repository', sub: 'host' }, { label: 'repository', sub: 'sdk', tone: 'err' }],
      rt: 'Used by', right: [{ label: 'platform', ent: 'dom:platform', sub: '43 dependencies' }, { label: 'orders', ent: 'dom:orders' }] }, 'domain');
    expect(sc.nodes.map((n) => [n.name, n.sub])).toEqual([['pay', undefined], ['platform', '2 dependencies'], ['repository', 'host · sdk'], ['orders', undefined]]);
    expect(sc.nodes.find((n) => n.name === 'repository')!.state).toBe('breaking');
    const pl = sc.nodes.find((n) => n.name === 'platform')!, me = sc.nodes[0];
    expect(sc.edges.filter((e) => e.ids === `${pl.id} ${me.id}` || e.ids === `${me.id} ${pl.id}`)).toHaveLength(2);
  });
  it('keeps every shown label off the geometry: the step faces and the track', () => {
    const m = hubSvc({ 'test>prod': gs }); const L = scene(stagesScene({ ...m, state: 'ok' }));
    const geo = L.occ.filter((o) => o.id === 'g'); expect(geo.length).toBeGreaterThan(0);
    for (const a of L.occ.filter((o) => !o.id)) for (const g of geo) expect(sat(a.q, g.q)).toBe(false);
  });
});

// RC39 (unified audit round 2 V39a / V44b), the property: for any name, every plate line is made of whole tokens of the
// name (a cut ends with '…' after a whole token), so no label reads 'fee-calcul' or 'stagi…'
describe('RC39 plate labels never break a token', () => {
  it('holds for generated names', async () => {
    const { tokensOf } = await import('./geo.ts');
    const words = ['edge', 'cluster', 'staging', 'fee', 'calculator', 'payments', 'webhooks', 'x', 'eu', 'west', '1', 'abcdefghijklmnopqrstuvwxyzabc'];
    const seps = ['-', '_', '.', '/', ' '];
    let seed = 7; const rnd = (k: number) => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed % k; };
    for (let r = 0; r < 400; r++) {
      const name = Array.from({ length: 1 + rnd(8) }, () => words[rnd(words.length)]).join(seps[rnd(seps.length)]);
      const toks = tokensOf(name).map((x) => x.replace(/[-_./ ]+$/, ''));
      for (const line of plateLines(name)) for (const piece of tokensOf(line.replace(/…$/, '')).map((x) => x.replace(/[-_./ ]+$/, '')).filter(Boolean))
        expect(toks, `${name} -> ${line}`).toContain(piece);
    }
  });
});

// RC40 (unified audit round 2 V43, R18-36): every glyph a drawing draws on a block or plate is in the one mark list the
// Legend renders, so no ring or icon goes unexplained
describe('RC40 one mark list', () => {
  it('explains every state glyph, the builder glyphs and the backup marks', async () => {
    const { MARKS, stateGlyph } = await import('./geo.ts');
    const { readFileSync } = await import('node:fs');
    const gs = new Set(MARKS.map((m) => m.g));
    for (const g of (['ok', 'attention', 'unknown', 'breaking'] as const).map(stateGlyph).filter(Boolean)) expect(gs, `state glyph ${g}`).toContain(g);
    // every literal glyph the builder and the data boxes put on a plate
    const src = ['views/arrives/ServiceBuilder.svelte', 'data/api/databox.ts'].map((f) => readFileSync(`${process.cwd()}/src/app/${f}`, 'utf8')).join('\n');
    for (const g of new Set(src.match(/[⧗✓✕▲]/g) ?? [])) expect(gs, `glyph ${g} drawn by the builder`).toContain(g);
    // and the Legend renders the list itself, with the edit-only ring while editing
    expect(readFileSync(`${process.cwd()}/src/app/iso/IsoStage.svelte`, 'utf8')).toMatch(/<h3>Marks<\/h3><Legend cls="marks" items=\{lg\.marks\}/);
    expect(MARKS.find((m) => m.k === 'port')?.edit).toBe(true);
  });
});

// audit r3 W31 (RC39) detectors: a version is never broken across a label's lines, and a scene of few models keeps names
import { plateLines as plW31, tokensOf as tkW31 } from './geo.ts';
describe('label layout (W31)', () => {
  it('never splits a version mid-number', () => {
    for (const s of ['payments-reconciler 1.9.1', 'jsonkit 1.9.0-preview.afcfc110 runs in prod', 'refunds-service-api 12.30.4']) {
      const ls = plW31(s, 22);
      for (const v of s.match(/\d+(?:\.\d+)+(?:-[0-9A-Za-z.]+)?/g) ?? []) expect(ls.some((l) => l.includes(v)) || ls.at(-1)!.endsWith('…'), `${s} → ${ls.join(' | ')}`).toBe(true);
    }
    expect(tkW31('a 1.2.3')).toEqual(['a ', '1.2.3']);
  });
  it('a scene of few models keeps its names when framed small (the CVE drawing at 1280)', () => {
    const src = Object.values(import.meta.glob('./IsoStage.svelte', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>)[0];
    expect(src).toMatch(/few \? 0\.2 : 0\.5/);
  });
});

// audit r3 W32 (RC40) detector: a mark explains itself where it sits: the plate's short line is the state its glyph stands for
import { klOf } from './scenes.ts';
describe('marks explain themselves (W32)', () => {
  it('a requester plate says its state beside its mark, never only its accepted range', () => {
    expect(klOf('accepts ^16.0.0 · not compliant')).toBe('not compliant');
    expect(klOf('offering')).toBe('offering');
    // R11-36: a line cut to fit says so with an ellipsis, at most 30 characters
    expect(klOf('exception · never safe to deploy before the vendor patch lands')).toMatch(/…$/);
    expect(klOf('exception · never safe to deploy before the vendor patch lands').length).toBeLessThanOrEqual(30);
    const css = Object.values(import.meta.glob('../styles/views.css', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>)[0];
    // the connect ring is no unexplained mark on every block: it shows only where it is pointed at or selected
    expect(css).not.toMatch(/\.iso-port \{[^}]*opacity: \.9/);
  });
});

// R4-28 (RC40): a focus drawing's caption names its sides by their plates, never Left/Right, and explains a glossary label
import { plateSaid } from './scenes.ts';
it('the caption matches the drawing: plates by name, a glossary label explained', () => {
  const sc = focusScene({ center: { label: 'Stripe' }, left: [{ label: 'checkout' }], right: [{ label: 'Argo CD' }], lt: 'Calls it', rt: 'Reported by' } as never);
  expect(sc.note).not.toMatch(/\b(Left|Right):/);
  expect(sc.note).toContain('On the plate “Reported by” (the data source that showed Pacto something');
  // R5-23 (RC40): the sentence names what the plate draws, never a template, and a plate that draws nothing says nothing
  expect(sc.note).toContain('On the plate “Calls it”: checkout.');
  expect(plateSaid('Hosts', [{ label: 'api.stripe.com' }, { label: '+3 more', grp: 'more:left' }])).toBe(' On the plate “Hosts”: api.stripe.com and 3 more.');
  expect(plateSaid('Hosts', [])).toBe('');
  expect(sc.note).not.toMatch(/: what [a-z]/);
});

// R5-23 (RC40): every legend list is the drawn list: each state, relation, mark and kind a legend names is drawn, and
// every glyph a model draws is explained, for every scene (property over generated scenes)
import { legendOf, stateGlyph as _STG, MARKS as _MK } from './geo.ts';
it('a legend names exactly what its drawing draws (R5-23)', () => {
  const sts = ['ok', 'attention', 'unknown', 'breaking'] as const, kinds = ['service', 'policy', 'offering-database', 'external'];
  const rels = [['calls', 'calls'], ['calls inferred', 'inferred'], ['consumes', 'consumes'], ['other', 'other']] as const;
  for (let seed = 1; seed < 60; seed++) {
    const r = (n: number) => (seed * 7919 + n * 104729) % 97;
    const nodes = Array.from({ length: 1 + (r(1) % 6) }, (_, i) => ({ kind: kinds[r(i + 2) % kinds.length], name: `n${i}`, state: sts[r(i + 9) % sts.length], ...(r(i + 3) % 5 === 0 ? { glyph: '⧗' } : {}) }));
    const edges = Array.from({ length: r(4) % 4 }, (_, i) => ({ cls: rels[r(i + 5) % rels.length][0] }));
    const lg = legendOf({ nodes, edges } as never, false, rels);
    expect(lg.states.every((st) => nodes.some((n) => n.state === st))).toBe(true);
    for (const n of nodes) { const g = n.glyph ?? _STG(n.state); if (g) expect(lg.marks.some((m) => m.g === g), `glyph ${g} explained`).toBe(true); }
    expect(lg.marks.every((m) => nodes.some((n) => (n.glyph ?? _STG(n.state)) === m.g))).toBe(true);
    expect(lg.edges.every(([c]) => edges.some((e) => c.split(' ').every((w) => e.cls.split(' ').includes(w))))).toBe(true);
    expect([...lg.kinds].sort()).toEqual([...new Set(nodes.map((n) => n.kind))].sort());
  }
  expect(legendOf({ nodes: [], edges: [] } as never, true).marks.map((m) => m.k), 'the edit ring only while editing').toEqual(_MK.filter((m) => m.edit).map((m) => m.k));
});
