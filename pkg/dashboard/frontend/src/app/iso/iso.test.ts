// The isometric scenes draw the recorded drawing for the same input (iso.fixtures.json), the nested delivery ladder keeps its order, and the scenes on
// real data never invent a model and never call an unknown fine.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import fixtures from './iso.fixtures.json';
import IsoStage from './IsoStage.svelte';
import { scene, ladderStack, sat, type INode, type IPlat, type IEdge, type Scene, type StackIn } from './geo.ts';
import { neighbourhood, deliveryRungs, ladderRows, stagesScene, ladderScene, focusScene } from './scenes.ts';
import { isoDlv } from '../data/api/delivery.ts';
import { canonAll } from '../kit/canon.ts';
import { measure } from '../kit/focus.ts';

// the copy's per-character estimates, by the label's font size, so both sides lay out the same widths
const PER: Record<string, number> = { 12: 6.9, 10.5: 5.9, 11: 6.1, 11.5: 6.6 };
measure.width = (t: string, font: string) => t.length * PER[/(\d+(?:\.\d+)?)px/.exec(font)![1]];
import type { ServiceModel } from '../data/api/entity.ts';

type Case = { stack?: Omit<StackIn, 'add' | 'plats' | 'edges'>; scene?: Omit<Scene, 'label'>; vb: string; html: string };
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
const svgOf = (html: string) => { const t = document.createElement('template'); t.innerHTML = `<svg><g class="vp">${html}</g></svg>`; return named(t.content.querySelector('.vp')!); };

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const stage = (sc: () => Scene, more: Record<string, unknown> = {}) => { const host = document.createElement('div'); document.body.append(host); app = mount(IsoStage, { target: host, props: { build: sc, label: 'Test', ...more } }); flushSync(); return host; };

describe('IsoStage draws the recorded scenes character for character', () => {
  for (const [id, c] of Object.entries(fx)) it(id, () => {
    expect(scene(build(id, c)).vb.join(' ')).toBe(c.vb);
    const host = stage(() => build(id, c));
    expect(canonAll(host.querySelector('svg.iso-svg .vp')!)).toBe(canonAll(svgOf(c.html)));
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
  it('leaves Details for the map on Escape and from the crumb', () => {
    let up = 0; const host = stage(sc, { crumb: 'checkout', level: 3, onUp: () => up++ });
    host.querySelector<HTMLButtonElement>('[data-iso-up]')!.click();
    host.querySelector('.iso-stage')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(up).toBe(2);
    expect(host.querySelector('[data-iso-lv="3"]')!.getAttribute('aria-current')).toBe('step');
  });
});
