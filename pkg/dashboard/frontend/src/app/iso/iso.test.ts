// The isometric scenes draw the recorded drawing for the same input (iso.fixtures.json), the nested delivery ladder keeps its order, and the scenes on
// real data never invent a model and never call an unknown fine.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import fixtures from './iso.fixtures.json';
import IsoStage from './IsoStage.svelte';
import { scene, ladderStack, sat, shapeOf, SHAPE, plateLines, type INode, type IPlat, type IEdge, type Scene, type StackIn } from './geo.ts';
import { neighbourhood, deliveryRungs, ladderRows, stagesScene, ladderScene, focusScene, fleetScene, clusterOfKey } from './scenes.ts';
import { isoDlv } from '../data/api/delivery.ts';
import { ringOf } from '../data/api/entity.ts';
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

describe('ladderStack nests delivery', () => {
  const sc = () => build('nested-ladder', fx['nested-ladder']);
  it('stands each rung higher than the one before, a gate on the step between two rungs, on one base', () => {
    const p = sc().plats; const rungs = p.filter((x) => x.cls?.startsWith('rung')); const steps = p.filter((x) => x.cls?.startsWith('gstep'));
    expect(rungs.map((r) => r.label)).toEqual(['dev', 'staging', 'audit', 'production']);
    rungs.forEach((r, i) => { if (i) { expect(r.z!).toBeGreaterThan(rungs[i - 1].z!); const g = steps[i - 1]; expect(g.x).toBeGreaterThan(rungs[i - 1].x + rungs[i - 1].w); expect(g.x + g.w).toBeLessThan(r.x); expect(g.z!).toBeLessThan(r.z!); expect(g.z!).toBeGreaterThan(rungs[i - 1].z!); } });
    expect(p.filter((x) => x.cls === 'base')).toHaveLength(1);
  });
  it('marks reached, now and ahead, flags now, and folds a fourth cluster into a chip', () => {
    const p = sc().plats.filter((x) => x.cls?.startsWith('rung'));
    expect(p.map((r) => r.cls)).toEqual(['rung reached', 'rung now', 'rung ahead', 'rung ahead']);
    expect(p[1].flags).toEqual([{ text: 'now · v1.2.0', cls: 'now' }]);
    expect(p[2].flags?.[0]).toMatchObject({ text: '+2 clusters', href: '#/stages/svc/audit' });
    expect(build('x', fx['nested-ladder-expanded']).plats.flatMap((r) => r.flags ?? [])).toEqual([]);
  });
  it('makes only problems glow and mutes what is ahead', () => {
    const n = sc().nodes;
    expect(n.filter((x) => x.halo).every((x) => x.state !== 'ok')).toBe(true);
    expect(n.filter((x) => x.dim).every((x) => x.state === 'ok')).toBe(true);
    expect(n.find((x) => x.name === 'production approval')!.focus).toBe(false);
  });
});

const svc = (o: Partial<ServiceModel> = {}): ServiceModel => ({
  name: 'checkout', version: '1.2.0', state: 'ok', team: 'team-a', domain: 'shop', consumers: [{ name: 'web', state: 'warn', domain: 'shop' }], deps: [{ name: 'orders', ext: false, required: true, compatibility: '^2.0.0', rangeStatus: 'in-range', recon: 'both', status: undefined, domain: 'shop' }],
  claims: [], targets: [], dlv: null, origin: undefined, ...o,
} as unknown as ServiceModel);

describe('the scenes on real data', () => {
  it('draws no provider, registry or agent Pacto did not read, and calls a dependency with no status unknown', () => {
    const sc = neighbourhood(svc());
    expect(sc.nodes.map((n) => n.kind).sort()).toEqual(['owner', 'service', 'service', 'service']);
    expect(sc.nodes.find((n) => n.name === 'orders')!.state).toBe('unknown');
    expect(sc.plats.map((p) => p.label)).not.toContain('Providers');
  });
  it('draws the offerings it consumes and who provides them', () => {
    const sc = neighbourhood(svc({ claims: [{ offering: 'postgresql', provider: 'pg-operator', phase: 'unknown', required: true, compatibility: '' }] }));
    expect(sc.nodes.find((n) => n.name === 'postgresql')).toMatchObject({ kind: 'offering-database', state: 'unknown' });
    expect(sc.nodes.find((n) => n.name === 'pg-operator')!.kind).toBe('producer');
  });
  const dlv: ServiceModel['dlv'] = { ladder: { id: 'l', name: 'default', path: ['dev', 'staging', 'prod'], gates: { 'staging>prod': [{ type: 'approval', label: 'approval', state: 'holding', rule: '', stages: 1 }], 'dev>staging': [{ type: 'readiness', label: 'readiness', state: 'clear', rule: '', stages: 1 }] } },
    rows: [{ env: 'prod', cluster: 'eu', held: false, unknown: false, ver: '1.1.0' }, { env: 'dev', cluster: 'this cluster', held: false, unknown: false, ver: '' }, { env: 'staging', cluster: 'eu', held: true, unknown: false, ver: '1.2.0' }], from: 'stages', why: '' };
  it('orders the rungs by the ladder, gates each step from the read and stands now where the version runs', () => {
    const t = (env: string, version: string) => ({ key: 'k/' + env, name: 'w-' + env, cluster: 'eu', ns: 'n', state: 'ok', comp: 'Compliant', env, version, match: 'exact', findings: 0, first: '' });
    const d = deliveryRungs(svc({ dlv, targets: [t('staging', '1.2.0'), t('prod', '1.1.0')] }))!;
    expect(d.rungs.map((r) => r.env.name)).toEqual(['dev', 'staging', 'prod']);
    expect(d.rungs.map((r) => r.gate?.state ?? null)).toEqual([null, 'ok', 'attention']);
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
  it('labels each call with the range it accepts, and a call no contract declares as inferred', () => {
    const sc = neighbourhood(svc({ consumers: [{ name: 'web', state: 'ok', domain: 'shop', compatibility: '^1.2.0', recon: 'both' }, { name: 'audit', state: 'ok', domain: 'shop', recon: 'observed' }], deps: [{ name: 'orders', ext: false, required: true, compatibility: '^2.0.0', rangeStatus: 'in-range', recon: 'observed', domain: 'shop' }] as never }));
    expect(sc.edges.map((e) => [e.label, e.cls]).filter(([l]) => l !== 'owns')).toEqual([['accepts ^1.2.0', 'called'], ['inferred', 'called inferred'], ['inferred', 'calls inferred']]);
  });
  it('groups a focus by environment from the environments the focus read names (#600 M15r)', () => {
    const m = svc({ consumers: [{ name: 'web', state: 'ok', domain: 'shop', recon: 'both' }, { name: 'batch', state: 'ok', domain: 'shop', recon: 'both' }], runsIn: { web: ['prod'] } } as never);
    const labels = neighbourhood(m, { by: 'env' }).plats.map((p) => p.label);
    expect(labels).toContain('prod');
    expect(labels).toContain('Where it runs is not read');
    expect(neighbourhood(m).plats.map((p) => p.label)).not.toContain('prod');
  });
  it('places a model that runs in several environments in each of them, each with its call (#600 M15s)', () => {
    const m = svc({ consumers: [{ name: 'web', state: 'ok', domain: 'shop', recon: 'both' }], runsIn: { web: ['staging', 'prod'] } } as never);
    const sc = neighbourhood(m, { by: 'env' });
    expect(sc.plats.map((p) => p.label)).toEqual(expect.arrayContaining(['staging', 'prod']));
    const webs = sc.nodes.filter((n) => n.name === 'web');
    expect(webs).toHaveLength(2);
    const me = sc.nodes.find((n) => n.sel)!;
    for (const w of webs) expect(sc.edges.some((e) => e.ids === `${w.id} ${me.id}`)).toBe(true);
  });
  it('ladderRows: each rung in ladder order opens its Stage, with the gate into it, its versions and its worst compliance', () => {
    const t = (env: string, version: string, comp = 'Compliant') => ({ key: 'k/' + env, name: 'w-' + env, cluster: 'eu', ns: 'n', state: 'ok', comp, env, version, match: 'exact', findings: 0, first: '' });
    const L = ladderRows(svc({ dlv, targets: [t('staging', '1.2.0', 'Warning'), t('prod', '1.1.0')] }))!;
    expect(L.from).toBe('stages');
    expect(L.rows.map((r) => [r.env, r.href, r.vers, r.comp, r.gate?.tone ?? null])).toEqual([
      ['dev', '#/stages/checkout/dev', [], 'Unknown', null], ['staging', '#/stages/checkout/staging', ['1.2.0'], 'Warning', 'ok'], ['prod', '#/stages/checkout/prod', ['1.1.0'], 'Compliant', 'warn']]);
    expect(L.rows[0].clusters).toEqual([{ name: 'this cluster', href: '' }]);
  });
  it('with no Stage read, the rungs are where its targets run: each opens its target, no gate, and the scenes say so', () => {
    const t = (env: string, cluster: string, comp: string) => ({ key: `u/${env}/Deployment/checkout`, name: 'checkout', cluster, ns: env, state: 'ok', comp, env, version: '1.2.0', match: 'exact', findings: 0, first: '' });
    const targets = [t('staging', 'production', 'Compliant'), t('production', 'production', 'NonCompliant'), { ...t('', 'production', 'Unknown'), key: 'u/x/Deployment/checkout' }];
    const env = { environments: [], ladders: [{ id: 'l', name: 'default', stations: ['staging', 'production'], services: 0, provenance: 'declared', source: '', segments: [{ from: 'staging', to: 'production', gates: [{ type: 'approval', state: 'holding', rule: 'one approval' }] }] }] };
    const d = isoDlv(env as never, 'checkout', targets);
    expect(d).toMatchObject({ from: 'targets', ladder: { name: 'default', gates: {} }, why: 'No Stage delivers checkout, so these are the environments its targets report.' });
    expect(d.rows.map((r) => r.env)).toEqual(['staging', 'production']);
    expect(isoDlv(null, 'checkout', targets).why).toMatch(/^Pacto reads no promoter here/);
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
    expect(sc.nodes.map((n) => n.name)).toEqual(['default', 'eu', 'redis', 'cache-svc']);
    expect(sc.plats.find((p) => p.label === 'dev')!.state).toBe('attention');
  });
  it('draws a focus spec with the entity in the middle and its kinds from its links', () => {
    const sc = focusScene({ center: { label: 'shop', tone: 'ok' }, lt: 'Teams', left: [{ label: 'team-a', ent: 'team:team-a' }], rt: 'Services', right: [{ label: 'checkout', ent: 'svc:checkout', tone: 'err' }, { label: 'x', more: true }] }, 'domain');
    expect(sc.nodes.map((n) => [n.name, n.kind, n.state])).toEqual([['shop', 'domain', 'ok'], ['team-a', 'owner', 'ok'], ['checkout', 'service', 'breaking']]);
    expect(sc.edges.map((e) => e.cls)).toEqual(['called', 'breaking']);
  });
  it('folds a focus side past seven into a "+N more" model that lists the rest, never a table', () => {
    const right = Array.from({ length: 12 }, (_, i) => ({ label: `s-${i}`, ent: `svc:s-${i}` }));
    const sc = focusScene({ center: { label: 'shop', tone: 'ok' }, rt: 'Services', right: [...right, { label: '30 more', more: true }] }, 'domain');
    const agg = sc.nodes.find((n) => n.more)!;
    expect(agg.name).toBe('+36 more');
    expect(sc.more![agg.more!]).toMatchObject({ title: '36 more · services', note: '30 more on the page this drawing is on.' });
    expect(sc.more![agg.more!].items.map((i) => i.name)).toEqual(right.slice(6).map((r) => r.label));
    expect(sc.note).not.toMatch(/table/);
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
    sc.plats.forEach((p, i) => { const named = L.plats.find((o) => o.title.startsWith(p.label) && o.name); if (p.label && !named) out.push(`platform ${p.label} draws no name`); void i; });
    for (const p of L.plats) if (p.name && /…$|\.\.$/.test(p.name.text)) out.push(`platform name ${p.name.text} is shortened`);
    for (const e of L.edges) if (e.lb && !e.lb.hide && /…$|\.\.$/.test(e.lb.text)) out.push(`conduit label ${e.lb.text} is shortened`);
    const on = (p: IPlat) => sc.nodes.some((n) => n.x! >= p.x && n.x! <= p.x + p.w && n.y! >= p.y && n.y! <= p.y + p.d);
    for (const p of sc.plats) if (!p.label && !on(p)) out.push('a platform with no model and no label');
    if (/table/i.test(sc.note || '')) out.push('the note sends the reader to a table');
    return out;
  };
  const reach = (sc: Scene) => new Set([...sc.nodes.filter((n) => !n.more).map((n) => n.name), ...Object.values(sc.more ?? {}).flatMap((m) => m.items.map((i) => i.name))]);
  const DOMS = ['search', 'risk', 'reviews', 'pricing', 'messaging', 'mobile', 'media', 'loyalty', 'identity', 'commerce', 'content', 'analytics', 'growth'];
  it('draws a fan-in of 13 one-caller domains on one compact platform, never a line of one-model platforms', () => {
    const consumers = DOMS.map((d) => caller(`${d}-svc`, d));
    const sc = neighbourhood(svc({ name: 'api-gateway', domain: 'platform', consumers, deps: [dep('auth-service', 'identity'), dep('orders', 'commerce'), dep('payments-service', 'payments')] as never }));
    expect(holds(sc)).toEqual([]);
    const callers = sc.plats.filter((p) => sc.nodes.some((n) => DOMS.some((d) => n.name === `${d}-svc`) && n.x! >= p.x && n.x! <= p.x + p.w && n.y! >= p.y && n.y! <= p.y + p.d));
    expect(callers.map((p) => p.label)).toEqual(['13 domains']);
    expect(DOMS.every((d) => reach(sc).has(`${d}-svc`))).toBe(true);
    // every caller accepts ^1.0.0: the label shows once, the other conduits say it on hover
    const shown = sc.edges.filter((e) => e.cls === 'called' && e.label === 'accepts ^1.0.0' && !e.hover);
    expect(shown).toHaveLength(1);
    expect(sc.note).not.toMatch(/table/);
  });
  for (const n of [10, 100, 1000]) it(`holds at ${n} callers and ${n} dependencies over many domains, the rest one "+N more" away`, () => {
    const consumers = Array.from({ length: n }, (_, i) => caller(`c-${i}`, `d-${i % 37}`, i % 11 ? 'ok' : 'err'));
    const deps = Array.from({ length: n }, (_, i) => dep(`p-${i}`, `e-${i % 23}`, `^${i % 3}.0.0`));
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
      expect(agg[0]).toMatchObject({ name: `+${(n - 15).toLocaleString('en-US')} more`, href: null });
    } else expect(agg).toHaveLength(0);
  });
  it('draws the callers a source observed and no contract declares (ringOf), and one more hop on request', () => {
    const ref = (key: string, businessDomain?: string) => ({ key, label: key, kind: 'service', businessDomain });
    const node = (key: string, x: object = {}) => ({ key, name: key, href: '/api/x', x: 0, y: 0, ...x });
    const ans = { columns: [{ hop: -2, total: 3, nodes: [node('edge-proxy')] }, { hop: -1, total: 3, nodes: [node('web'), node('audit-log', { inferred: true }), node('shop/Deployment', { inferred: true })] }, { hop: 1, total: 1, nodes: [node('orders')] }, { hop: 2, total: 1, nodes: [node('ledger')] }],
      edges: [{ from: ref('edge-proxy', 'edge'), to: ref('web', 'shop') }, { from: ref('web', 'shop'), to: ref('payments-service') }, { from: ref('audit-log', 'ops'), to: ref('payments-service') }, { from: ref('shop/Deployment'), to: ref('payments-service') }, { from: ref('payments-service'), to: ref('orders', 'shop') }, { from: ref('orders', 'shop'), to: ref('ledger', 'finance') }] };
    const base = svc({ name: 'payments-service', consumers: [caller('web', 'shop')], deps: [dep('orders', 'shop')] as never });
    const r = ringOf(base, ans as never);
    expect(r.seenCallers.map((c) => [c.name, c.recon, c.state, c.domain ?? ''])).toEqual([['audit-log', 'observed', 'inferred', 'ops'], ['shop/Deployment', 'observed', 'inferred', '']]);
    expect(r.far).toMatchObject({ callers: [{ name: 'edge-proxy', domain: 'edge' }], callees: [{ name: 'ledger', domain: 'finance' }], callersTotal: 3, calleesTotal: 1 });
    const m = { ...base, ...r };
    const sc = neighbourhood(m);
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
});

describe('IsoStage', () => {
  const sc = () => build('nested-ladder', fx['nested-ladder']);
  it('opens the Models list, scrolls it without zooming the scene and closes it with Escape', () => {
    const host = stage(sc);
    const btn = host.querySelector<HTMLButtonElement>('[data-iso-leg]')!;
    btn.click(); flushSync();
    const leg = host.querySelector('.iso-leg')!;
    expect(btn.getAttribute('aria-expanded')).toBe('true');
    expect(leg.querySelectorAll('li[data-kind]').length).toBeGreaterThan(25);
    const before = host.querySelector('.vp')!.getAttribute('transform');
    const w = new WheelEvent('wheel', { deltaY: -120, bubbles: true, cancelable: true }); leg.dispatchEvent(w); flushSync();
    expect(w.defaultPrevented).toBe(false);
    expect(host.querySelector('.vp')!.getAttribute('transform')).toBe(before);
    leg.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); flushSync();
    expect(host.querySelector('.iso-leg')).toBeNull();
  });
  it('zooms with the buttons and opens a model page on Enter', () => {
    const host = stage(sc);
    host.querySelector<HTMLButtonElement>('[data-z="1.25"]')!.click(); flushSync();
    expect(host.querySelector('.vp')!.getAttribute('transform')).toContain('scale(1.250)');
    const n = host.querySelector<SVGElement>('.iso-n[role=link]')!;
    n.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); flushSync();
    expect(location.hash).toBe('#/build');
  });
  it('opens what a "+N more" model holds in the side panel and closes it with Escape', () => {
    const consumers = Array.from({ length: 40 }, (_, i) => ({ name: `c-${i}`, state: 'ok', domain: 'd' }));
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
});

// The whole fleet (#600 M15n3): one platform per group, its services worst first, an aggregate past nine, the environment
// grouping nests clusters inside each environment, nothing is left as an empty slab and the drawing keeps its shape at
// every cardinality.
describe('fleetScene', () => {
  const tally = { services: { matched: 0, expectedOnly: 0, observedOnly: 0, insufficient: 0 }, dependencies: { matched: 0, expectedOnly: 0, observedOnly: 0, insufficient: 0 } };
  const grp = (key: string, services: number, kind = 'domain', errors = 0) => ({ key, label: key, kind, services, inferred: 0, x: 0, y: 0, r: 1, match: tally, attention: { errors, warnings: 0, info: 0, worst: [] } }) as never;
  const nodes = (g: string, n: number, over: (i: number) => object = () => ({})) => Array.from({ length: n }, (_, i) => ({ key: `${g}/s${i}`, name: `${g}-s${i}`, x: 0, y: 0, ...over(i) }));
  const empty = (sc: Scene) => { const L = scene(sc); return L.plats.filter((p) => !p.name && !sc.nodes.some((n) => { const pl = sc.plats.find((q) => q.label === p.title.split(' · ')[0]); return pl && n.x! >= pl.x && n.x! <= pl.x + pl.w && n.y! >= pl.y && n.y! <= pl.y + pl.d; })); };

  it('keeps the whole fleet within the 200 items a view draws at once (#600 M15r, e2e/stress.spec.ts MAX_ITEMS)', () => {
    const gs = Array.from({ length: 30 }, (_, i) => grp(`d${i}`, 300));
    const sc = fleetScene({ groups: gs, groupBy: 'domain', lens: 'both', page: (k) => ({ nodes: nodes(k, 120), total: 300 }) });
    const L = scene(sc);
    expect(L.nodes.length + L.plats.length + L.edges.length).toBeLessThanOrEqual(200);
  });

  it('draws one platform per group with its services worst first, and an aggregate past nine when twelve groups share it', () => {
    const page = (k: string) => (k === 'pay' ? { nodes: nodes('pay', 14, (i) => (i === 13 ? { severity: 'error' } : {})), total: 14 } : k === 'shop' ? { nodes: nodes('shop', 2), total: 2 } : undefined);
    const sc = fleetScene({ groups: [grp('shop', 2), grp('pay', 14, 'domain', 1), ...Array.from({ length: 10 }, (_, i) => grp(`z${i}`, 1))], groupBy: 'domain', lens: 'both', page });
    expect(sc.plats.map((p) => p.label).slice(0, 2)).toEqual(['pay', 'shop']);
    const pay = sc.nodes.filter((n) => n.name.startsWith('pay') || n.more === 'group:pay');
    expect(pay[0]).toMatchObject({ name: 'pay-s13', state: 'breaking' });
    expect(pay.at(-1)).toMatchObject({ name: '+6 more', more: 'group:pay' });
    expect(sc.more!['group:pay'].items).toHaveLength(6);
    // three groups share the drawing: each draws up to 36
    expect(fleetScene({ groups: [grp('pay', 14)], groupBy: 'domain', lens: 'both', page }).nodes.some((n) => n.more)).toBe(false);
  });

  it('stands one counting model, unknown, for a group whose services are not read yet', () => {
    const sc = fleetScene({ groups: [grp('pay', 40)], groupBy: 'domain', lens: 'both', page: () => undefined });
    expect(sc.nodes).toEqual([expect.objectContaining({ name: '40 services', state: 'unknown', href: null })]);
  });

  it('nests each environment\'s clusters inside it, every target on the cluster it runs on', () => {
    const page = () => ({ nodes: [{ key: 'eu-prod/ns/k8s/a', name: 'a', x: 0, y: 0 }, { key: 'us-prod/ns/k8s/b', name: 'b', x: 0, y: 0 }], total: 2 });
    const sc = fleetScene({ groups: [grp('prod', 2, 'environment')], groupBy: 'environment', lens: 'both', page });
    const base = sc.plats.find((p) => p.label === 'prod')!, cls = sc.plats.filter((p) => p.label === 'eu-prod' || p.label === 'us-prod');
    expect(cls).toHaveLength(2);
    for (const c of cls) { expect(c.z).toBeGreaterThan(0); expect(c.x).toBeGreaterThanOrEqual(base.x); expect(c.x + c.w).toBeLessThanOrEqual(base.x + base.w + 1e-6); }
    const a = sc.nodes.find((n) => n.name === 'a')!, eu = cls.find((c) => c.label === 'eu-prod')!;
    expect(a.x! >= eu.x && a.x! <= eu.x + eu.w && a.y! >= eu.y && a.y! <= eu.y + eu.d).toBe(true);
    expect(clusterOfKey('ns/k8s/a')).toBe('this cluster');
    // a cluster reads by its name, never the id its target keys carry (#600 M15r: copy a person can read)
    const named = fleetScene({ groups: [grp('prod', 2, 'environment')], groupBy: 'environment', lens: 'both', page, clusterName: (id) => (id === 'eu-prod' ? 'Europe' : undefined) });
    expect(named.plats.map((p) => p.label)).toEqual(expect.arrayContaining(['Europe', 'us-prod']));
  });

  it('leaves out what the lens and Show inferred hide, and dims what a mode does not emphasise', () => {
    const page = () => ({ nodes: nodes('pay', 3, (i) => (i === 0 ? { inferred: true } : i === 1 ? { severity: 'warning' } : {})), total: 3 });
    expect(fleetScene({ groups: [grp('pay', 3)], groupBy: 'domain', lens: 'expected', page }).nodes.map((n) => n.name)).not.toContain('pay-s0');
    expect(fleetScene({ groups: [grp('pay', 3)], groupBy: 'domain', lens: 'both', inferred: false, page }).nodes.map((n) => n.name)).not.toContain('pay-s0');
    const sc = fleetScene({ groups: [grp('pay', 3)], groupBy: 'domain', lens: 'both', mode: { kind: 'problems' }, page });
    expect(sc.nodes.filter((n) => !n.dim).map((n) => n.name)).toEqual(['pay-s1']);
  });

  it('folds the groups past twenty into one platform whose model lists them', () => {
    const gs = Array.from({ length: 30 }, (_, i) => grp(`d${i}`, 30 - i));
    const sc = fleetScene({ groups: gs, groupBy: 'domain', lens: 'both', page: () => undefined });
    expect(sc.plats).toHaveLength(20);
    expect(sc.more!['groups:more'].items).toHaveLength(11);
  });

  for (const n of [1, 10, 100, 1000]) for (const groupBy of ['domain', 'team', 'environment'] as const) it(`keeps its shape and draws no empty slab at x${n}, grouped by ${groupBy}`, () => {
    const G = Math.min(40, 3 * n), per = 8 * n;
    const gs = Array.from({ length: G }, (_, i) => grp(`g${i}`, per, groupBy === 'environment' ? 'environment' : 'domain', i % 3));
    const page = (k: string) => ({ nodes: nodes(k, Math.min(per, 120), (i) => ({ key: groupBy === 'environment' ? `c${i % 4}/ns/k8s/${k}-${i}` : `${k}/s${i}`, severity: i % 5 ? undefined : 'warning' })), total: per });
    const sc = fleetScene({ groups: gs, groupBy, lens: 'both', page });
    const s = shapeOf(scene(sc));
    expect(s.aspect).toBeLessThanOrEqual(SHAPE.aspect);
    expect(s.ink).toBeGreaterThanOrEqual(SHAPE.ink);
    expect(empty(sc)).toEqual([]);
    // at most twenty groups of nine models (an environment shares its nine among its clusters, at least three each)
    expect(sc.nodes.length).toBeLessThanOrEqual(20 * (groupBy === 'environment' ? 12 : 9) + 1);
  });
});

// a long model name wraps to a two-line plate instead of an ellipsis (#600 M15r)
describe('plateLines', () => {
  it('breaks a long name after a separator, keeps a short one whole and cuts only past two lines', () => {
    expect(plateLines('orders')).toEqual(['orders']);
    expect(plateLines('payments-api-gateway-long-name')).toEqual(['payments-api-gateway-', 'long-name']);
    expect(plateLines('abcdefghijklmnopqrstuvwxyz')).toEqual(['abcdefghijklmnopqrstuv', 'wxyz']);
    expect(plateLines('a-' + 'x'.repeat(60))[1]).toMatch(/…$/);
    const L = scene({ label: 't', plats: [], edges: [], nodes: [{ kind: 'service', name: 'payments-api-gateway-long-name', state: 'ok', x: 0, y: 0 }] });
    expect(L.nodes[0].plate).toMatchObject({ text: 'payments-api-gateway-', text2: 'long-name', ph: 32 });
    expect(L.nodes[0].aria).not.toMatch(/full name/);
  });
});
