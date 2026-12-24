// The server-computed facts on every surface that draws them (unified audit round 11, R11-01, RC12): the fixture is the
// demo server's own answers (examples/demo TestFactsUIFixture writes it from the real handlers, holds the server's
// invariant that the domains' erring services sum to the fleet's, and fails when the file goes stale). The real Home
// Problems fold, Home's Domains and Teams lists and the advisory page are mounted on it; a domain page and a team page are
// loaded through their own load paths (loadDomain, loadOwner and the team's attention read), every request answered from
// what the demo handlers answered (FX.http, any other request 404). Each figure they draw (data-fig-value under its fact
// key) is the server's, so a domain's ✕, its team's ✕, its Home row's ✕ and Home's ✕ come from one count.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { mount, unmount, flushSync } from 'svelte';
import type { ProductAttentionList, ProductAffected } from '../../lib/api.ts';
import ViewDomain from '../views/entity/ViewDomain.svelte';
import OvFolds from '../views/home/OvFolds.svelte';
import ViewVuln from '../views/arrives/ViewVuln.svelte';

type Tally = Pick<ProductAttentionList, 'total' | 'severities' | 'services'>;
type MapAnswer = { groups: { key: string; label?: string; kind: string; attention: { errorServices: number; warningServices: number } }[] };
const FX: { attention: ProductAttentionList; domains: Record<string, Tally>; affected: ProductAffected; map: { domain: MapAnswer; team: MapAnswer }; http: Record<string, unknown> } = JSON.parse(readFileSync('src/app/data/testdata/demo-facts.json', 'utf8'));
// the network, as the demo server answered each request the pages send (examples/demo pageReads); anything else is 404
vi.stubGlobal('fetch', vi.fn(async (q: Request | string) => {
  const u = new URL(typeof q === 'string' ? q : q.url, 'http://x'), k = u.pathname + u.search;
  return k in FX.http ? new Response(JSON.stringify(FX.http[k]), { status: 200, headers: { 'content-type': 'application/json' } }) : new Response('{"title":"not in the fixture"}', { status: 404, headers: { 'content-type': 'application/json' } });
}));
const { loadDomain, loadOwner } = await import('./api/entity.ts');
const { default: ViewOwner } = await import('../views/entity/ViewOwner.svelte');
const { default: MapList } = await import('../views/home/MapList.svelte');
const SUBJECTS = ['payments', 'checkout'];
const settle = async () => { for (let i = 0; i < 20; i++) { await Promise.resolve(); await new Promise((r) => setTimeout(r, 2)); } flushSync(); };

let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { for (const a of apps) unmount(a); apps = []; document.body.innerHTML = ''; });
const put = (C: any, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C, { target: d, props } as never)); flushSync(); return d; };
// the figure an element draws under a fact key, as stress.spec's factProblems reads it
const fig = (d: Element, key: string) => { const el = d.querySelector(`[data-fact="${key}"]`); return el ? Number(el.getAttribute('data-fig-value') ?? el.textContent!.match(/\d+/)?.[0]) : null; };
const meta = FX.attention.meta;

describe('the server-computed facts, drawn from the demo server\'s answers', () => {
  it('Home\'s Problems fold draws findings.open, services.error and services.warning as the server counts them', () => {
    const d = put(OvFolds, { items: FX.attention.items ?? [], externals: null, group: 'domain', hash: '#/', map: { groups: [], ribbons: [], totals: { services: 0 } }, truncated: FX.attention.truncated, total: FX.attention.total, services: FX.attention.services });
    expect(fig(d, 'findings.open')).toBe(FX.attention.total);
    expect(fig(d, 'services.error')).toBe(FX.attention.services.errors);
    expect(fig(d, 'services.warning')).toBe(FX.attention.services.warnings);
  });

  // R11-01: Home's Domains list draws each domain's services at their worst finding (never its findings), and the rows sum to
  // Home's ✕ as the server's invariant says (each service has one domain)
  it('Home\'s Domains rows draw services.error per domain, and sum to Home\'s ✕', () => {
    const d = put(MapList, { map: FX.map.domain, group: 'domain', clusters: null });
    const rows = [...d.querySelectorAll('[data-fact="services.error"]')];
    const sum = rows.reduce((n, el) => n + Number(el.textContent), 0);
    for (const el of rows) {
      const k = el.getAttribute('data-fig-scope')!.replace(/^view:dom:/, '');
      expect(Number(el.textContent), k).toBe(FX.domains[k].services.errors);
    }
    const home = put(OvFolds, { items: FX.attention.items ?? [], externals: null, group: 'domain', hash: '#/', map: { groups: [], ribbons: [], totals: { services: 0 } }, total: FX.attention.total, services: FX.attention.services });
    // the services with no domain sit in the (none) group, which the list leaves out of its domain rows
    const none = FX.map.domain.groups.filter((g) => g.key.startsWith('(')).reduce((n, g) => n + g.attention.errorServices, 0);
    expect(sum + none).toBe(fig(home, 'services.error'));
    expect(rows.length).toBeGreaterThan(0);
  });

  it.each(SUBJECTS)('the %s domain page, loaded through loadDomain, draws the count its Home row draws', async (s) => {
    const r = await loadDomain(s);
    const m = (r as { model?: unknown }).model;
    expect(m, 'the domain page loads').toBeTruthy();
    const d = put(ViewDomain, { m });
    const row = put(MapList, { map: FX.map.domain, group: 'domain', clusters: null }).querySelector(`[data-fact="services.error"][data-fig-scope="view:dom:${s}"]`);
    expect(fig(d, 'services.error')).toBe(FX.domains[s].services.errors);
    expect(fig(d, 'services.error')).toBe(row ? Number(row.textContent) : 0);
    expect(fig(d, 'services.warning')).toBe(FX.domains[s].services.warnings);
  });

  it.each(SUBJECTS)('the %s team page, loaded through loadOwner, draws the count its Home Teams row draws', async (s) => {
    const r = await loadOwner(s);
    const m = (r as { model?: { name: string } }).model!;
    expect(m, 'the team page loads').toBeTruthy();
    const d = put(ViewOwner, { m });
    await settle();
    const team = FX.http[`/api/fleet/attention?scope=teams&teams=team%3A${s}&limit=500`] as ProductAttentionList;
    const g = FX.map.team.groups.find((x) => x.key === `team:${s}`)!;
    expect(fig(d, 'services.error'), 'the team header').toBe(team.services.errors);
    expect(fig(d, 'services.error'), 'the team header against its Home Teams row').toBe(g.attention.errorServices);
    if (FX.domains[s]) expect(team.services.errors >= 0 && g.attention.errorServices >= 0).toBe(true);
  });

  it('the advisory page draws cve.consumers and sbom.missing as the server counts them, never from one page of revisions', () => {
    const d = put(ViewVuln, { id: FX.affected.query, adv: FX.affected, gates: [] });
    expect(fig(d, 'cve.consumers')).toBe(FX.affected.summary.consumers);
    if (FX.affected.summary.missingSbom) expect(fig(d, 'sbom.missing')).toBe(FX.affected.summary.missingSbom);
    expect(FX.affected.summary.consumers).toBeGreaterThan(0);
  });
});
