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
import golden from './testdata/facts-demo.json' with { type: 'json' };
import { isTeamKey, ownerName, sameTeam } from '../../lib/team.ts';
import demoMap from './testdata/map-demo.json' with { type: 'json' };

const served = golden as unknown as Served;
const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 's', asOf: '2026-11-30T15:18:00Z', completeness: 'complete' };
const es = { parts: [], worst: 0, reason: '' };
const scoped = (key: string, at: 'team' | 'domain') => Object.entries(served).filter(([k]) => k.startsWith(key + '|') && (at === 'team' ? /^[^|]+\|[^|]+\|\|/.test(k) : /^[^|]+\|\|[^|]+\|/.test(k))).map(([k, f]) => [k.split('|')[at === 'team' ? 1 : 2], f.total] as const);
// the demo's real fleet map groups (testdata/map-demo.json, GET /api/fleet/map by team and by domain, kept current by examples/demo
// TestFactsGolden): no number is seeded, so a ✕ or ▲ Home draws from the map is held to the served fact of its scope
type DemoGroup = { key: string; label: string; kind: string; services: number; attention: { errors: number; warnings: number } };
const around = (by: 'team' | 'domain', key: string) => { const all = realGroups(by); return [all.find((g) => same(g.key, key))!, ...all.filter((g) => !same(g.key, key)).slice(0, 4)].filter(Boolean); };
const realGroups = (by: 'team' | 'domain') => (demoMap as Record<string, DemoGroup[]>)[by].map((g) => ({ ...g, inferred: 0, x: 0, y: 0, r: 10, match: {}, attention: { ...g.attention, info: 0, worst: [] } }));
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
// the error figure a page draws: Home's row by its data-fact span, a page header by its verdict or its ✕
// RC38: a team key names its team in every spelling (team:checkout-team is the group team:checkout), as the server reads it
const same = (a: string, b: string) => a === b || (isTeamKey(a) && isTeamKey(b) && sameTeam(a, b));
const homeRow = (key: string) => { const label = realGroups('team').concat(realGroups('domain')).find((g) => same(g.key, key))?.label || key; const a = document.querySelector(`#map-list li a[data-ent$=":${label}"]`) as HTMLElement | null; return a?.closest('li')?.querySelector('[data-fact="services.error"]')?.textContent?.match(/✕\s*(\d+)/)?.[1] ?? (a ? '0' : null); };

// the lists are pages of the served teams.attention and domains.attention rows (kit/FactList): page until the row is drawn
const pagedTo = async (key: string, page: string, base: string) => { for (let p = 1; p <= 8 && !document.querySelector(`#map-list li a[data-ent$=":${realGroups('team').concat(realGroups('domain')).find((g) => same(g.key, key))?.label || key}"]`); p++) { location.hash = `${base}&${page}=${p}`; await settle(); } };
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
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'team', groups: around('team', team) as never }), group: 'team' } });
    await settle();
    await pagedTo(team, 'olp', '#/?group=team');
    const onHome = homeRow(team);
    unmount(app); app = null; document.body.innerHTML = '';
    const d = { meta, entityStatus: es, entity: { kind: 'owner', key: team, label: ownerName(team) }, owner: { services: { total: 0, items: [] } } };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, null, { list: [], total: 0 }) } });
    await settle();
    // text diet (2026-12-29): the header no longer repeats its figures in a verdict sentence; its ✕ figure is the services.error
    const onPage = document.querySelector('.ph [data-fact="services.error"]')?.textContent?.match(/(\d+)/)?.[1] ?? document.querySelector('.ph')?.textContent;
    expect([onHome, onPage]).toEqual([String(n), String(n)]);
  });
  // RC12: Home's teams card draws ✕ in two places, a row's served span and the Most errors chips; on the real map answer
  // every one of them is its team's services.error (the map's group marks and the fact are one rule, fleet.WorstSeverity)
  it('every ✕ on Home\'s teams card, the Most errors chips included, is its team\'s services.error', async () => {
    serveFacts(served);
    location.hash = '#/?group=team';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'team', groups: realGroups('team') as never }), group: 'team' } });
    await settle();
    const want = Object.fromEntries(teams);
    const chips = [...document.querySelectorAll<HTMLAnchorElement>('#map-list .ofoot a.chipl')].map((a) => [a.dataset.ent!.slice(a.dataset.ent!.indexOf(':') + 1), a.textContent!.match(/✕\s*(\d+)/)?.[1]] as const);
    expect(chips.length, 'the Most errors chips are drawn').toBeGreaterThan(0);
    const key = (label: string) => realGroups('team').find((g) => (g.label || g.key) === label)?.key ?? label;
    for (const [label, n] of chips) expect([label, Number(n)]).toEqual([label, want[key(label)]]);
  });
  it.each(domains.filter(([, n]) => n > 0).slice(0, 6))('domain %s: Home\'s domains list and the domain page show the same services.error', async (dom, n) => {
    serveFacts(served);
    location.hash = '#/?group=domain';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'domain',  groups: around('domain', dom) as never }), group: 'domain' } });
    await settle();
    // the ranked list is a page of the served domains.attention rows (RC12): a domain past the seventh is on a later page
    await pagedTo(dom, 'mlp', '#/?group=domain');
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
// drawing centre (✕ N ▲ M), mounted on the one served answer of the demo. Home's ▲ is its own figure, the row's services.warning
// span (a warning count is never drawn inside the errors' figure)
describe('services.warning: one number on Home and the team page', () => {
  const warn = scoped('services.warning', 'team');
  it('the fixture has teams with warnings', () => { expect(warn.filter(([, n]) => n > 0).length).toBeGreaterThan(0); });
  it.each(warn.filter(([, n]) => n > 0).slice(0, 6))('team %s: the ▲ on Home is the team page\'s', async (team, n) => {
    serveFacts(served);
    location.hash = '#/?group=team';
    app = mount(MapList, { target: document.body, props: { map: mapAnswer('s', { groupBy: 'team', groups: around('team', team) as never }), group: 'team' } });
    await settle();
    await pagedTo(team, 'olp', '#/?group=team');
    const a = document.querySelector(`#map-list li a[data-ent$=":${realGroups('team').find((g) => g.key === team)?.label || team}"]`) as HTMLElement | null;
    const onHome = a?.closest('li')?.querySelector('[data-fact="services.warning"]')?.textContent?.match(/▲\s*(\d+)/)?.[1];
    unmount(app); app = null; document.body.innerHTML = '';
    const d = { meta, entityStatus: es, entity: { kind: 'owner', key: team, label: ownerName(team) }, owner: { services: { total: 0, items: [] } } };
    app = mount(ViewOwner, { target: document.body, props: { m: ownerModel(d as never, null, { list: [], total: 0 }) } });
    await settle();
    const onPage = document.body.textContent?.match(/▲ (\d+)/)?.[1];
    expect([onHome, onPage]).toEqual([String(n), String(n)]);
  });
});
