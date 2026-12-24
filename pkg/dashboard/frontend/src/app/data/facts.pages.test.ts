// R11-01 (RC12), round 12 lane facts: one key shows one number on every page that draws it. On the demo's served facts
// (testdata/facts-demo.json, the tab's GET /api/facts answer per team and domain, kept current by examples/demo
// TestFactsGolden), Home's teams list, a team page, Home's domains list and a domain page are mounted with the same fixture:
// each team's ✕ on Home is its team page's error count, each domain's ✕ on Home is its domain page's, and the number is the
// served fact's, never a count of the page's own rows ("8 errors" in the team header beside ✕11 on the map and 2 on the
// domain page).
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount } from 'svelte';
import MapList from '../views/home/MapList.svelte';
import ViewOwner from '../views/entity/ViewOwner.svelte';
import ViewDomain from '../views/entity/ViewDomain.svelte';
import { mapAnswer } from '../../lib/fleetMap/testkit.ts';
import { ownerModel, domainModel } from './api/entity.ts';
import { serveFacts, settle, type Served } from './facts.testkit.ts';
import golden from './testdata/facts-demo.json';

const served = golden as unknown as Served;
const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: '2026-11-30T15:18:00Z', completeness: 'complete' };
const es = { parts: [], worst: 0, reason: '' };
const scoped = (key: string, at: 'team' | 'domain') => Object.entries(served).filter(([k]) => k.startsWith(key + '|') && (at === 'team' ? /^[^|]+\|[^|]+\|\|/.test(k) : /^[^|]+\|\|[^|]+\|/.test(k))).map(([k, f]) => [k.split('|')[at === 'team' ? 1 : 2], f.total] as const);
const group = (kind: string, key: string) => ({ key, label: key, kind, services: 1, inferred: 0, x: 0, y: 0, r: 10, match: {}, attention: { errors: 99, warnings: 99, worst: [] } });
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
// the error figure a page draws: Home's row by its data-fact span, a page header by its verdict or its ✕
const homeRow = (key: string) => { const a = document.querySelector(`#map-list a[data-ent$=":${key}"]`) as HTMLElement | null; return a?.closest('li')?.querySelector('[data-fact="services.error"]')?.textContent?.match(/✕\s*(\d+)/)?.[1] ?? (a ? '0' : null); };

describe('one key, one number on every page (R11-01)', () => {
  const teams = scoped('services.error', 'team');
  const domains = scoped('services.error', 'domain');
  it('the fixture is the demo answer, with teams and domains that have errors', () => {
    expect(teams.filter(([, n]) => n > 0).length).toBeGreaterThan(3);
    expect(domains.filter(([, n]) => n > 0).length).toBeGreaterThan(1);
  });
  it.each(teams.filter(([, n]) => n > 0).slice(0, 6))('team %s: Home\'s teams list and the team page show the same services.error', async (team, n) => {
    serveFacts(served);
    location.hash = '#/?group=team';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'team', groups: [team, ...teams.map(([k]) => k).filter((k) => k !== team).slice(0, 4)].map((k) => group('team', k)) as never }), group: 'team', clusters: null } });
    await settle();
    const onHome = homeRow(team);
    unmount(app); app = null; document.body.innerHTML = '';
    const d = { meta, entityStatus: es, entity: { kind: 'owner', key: team, label: team.replace(/^team:/, '') }, owner: { services: { total: 0, items: [] } } };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, null, { list: [], total: 0 }) } });
    await settle();
    const onPage = document.querySelector('.ph')?.textContent?.match(/(\d+) (?:services? (?:has|have) an error|errors?)/)?.[1] ?? document.querySelector('.ph')?.textContent;
    expect([onHome, onPage]).toEqual([String(n), String(n)]);
  });
  it.each(domains.filter(([, n]) => n > 0).slice(0, 6))('domain %s: Home\'s domains list and the domain page show the same services.error', async (dom, n) => {
    serveFacts(served);
    location.hash = '#/?group=domain';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'domain', groups: [dom, ...domains.map(([k]) => k).filter((k) => k !== dom).slice(0, 4)].map((k) => group('domain', k)) as never }), group: 'domain', clusters: null } });
    await settle();
    const onHome = homeRow(dom);
    unmount(app); app = null; document.body.innerHTML = '';
    const d = { meta, entityStatus: es, entity: { kind: 'domain', key: dom, label: dom }, domain: { services: { total: 0, items: [] } } };
    app = mount(ViewDomain, { target: document.body, props: { m: domainModel(d as never) } });
    await settle();
    const onPage = document.querySelector('[data-fig="services.error"]')?.textContent;
    expect([onHome, onPage]).toEqual([String(n), String(n)]);
    expect(document.querySelectorAll('.folds .chipl').length, 'the fold lists the fact\'s rows').toBe(Math.min(12, n));
  });
});

// round 12 (lane facts), item 12: the same two real surfaces for services.warning: Home's teams list's ▲ and the team page's
// drawing centre (✕ N ▲ M), mounted on the one served answer of the demo
describe('services.warning: one number on Home and the team page', () => {
  const warn = scoped('services.warning', 'team');
  it('the fixture has teams with warnings', () => { expect(warn.filter(([, n]) => n > 0).length).toBeGreaterThan(0); });
  it.each(warn.filter(([, n]) => n > 0).slice(0, 6))('team %s: the ▲ on Home is the team page\'s', async (team, n) => {
    serveFacts(served);
    location.hash = '#/?group=team';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'team', groups: [team, ...warn.map(([k]) => k).filter((k) => k !== team).slice(0, 4)].map((k) => group('team', k)) as never }), group: 'team', clusters: null } });
    await settle();
    const a = document.querySelector(`#map-list a[data-ent$=":${team}"]`) as HTMLElement | null;
    const onHome = a?.closest('li')?.querySelector('[data-fact="services.error"]')?.textContent?.match(/▲\s*(\d+)/)?.[1];
    unmount(app); app = null; document.body.innerHTML = '';
    const d = { meta, entityStatus: es, entity: { kind: 'owner', key: team, label: team.replace(/^team:/, '') }, owner: { services: { total: 0, items: [] } } };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, null, { list: [], total: 0 }) } });
    await settle();
    const onPage = document.body.textContent?.match(/▲ (\d+)/)?.[1];
    expect([onHome, onPage]).toEqual([String(n), String(n)]);
  });
});
