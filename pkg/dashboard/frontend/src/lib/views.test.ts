import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { navGroups, legacyNav } from './nav.ts';
import { ROUTE_REGISTRY } from './routes.ts';

/**
 * The view inventory (views.yaml, #600): one entry per route view, sidebar item and
 * page block, saying what it answers, who reads it, what it duplicates and what the
 * redesign makes of it. These tests keep the record total and honest: a new route or
 * sidebar item without an entry fails, a removed or merged entry says where its
 * capability went and every entry names its CLI and MCP equivalent or why it has none.
 * internal/cli/surface_parity_test.go checks the other side: the commands and tools
 * named here exist, and no parity reason cites a page this record drops.
 */

interface Entry {
  id: string;
  kind: string;
  page: string;
  question: string;
  users: string[];
  duplicates?: string[];
  decision: string;
  destination: string;
  into?: string;
  view?: string;
  nav?: string;
  added?: string;
  cli?: string;
  mcp?: string;
  reason?: string;
  withPortal: string;
  mockup: string;
}

const ROOT = process.cwd(); // vitest runs from the frontend package root
const doc = load(readFileSync(join(ROOT, 'views.yaml'), 'utf8')) as {
  numbers: {
    before: { navItems: number; views: number; pages: Record<string, { blocks: number; aboveFold: number }> };
    after: { navItems: number; views: number };
  };
  entries: Entry[];
};
const entries = doc.entries;
const byId = new Map(entries.map((e) => [e.id, e]));
const of = (kind: string) => entries.filter((e) => e.kind === kind);

/** routeViews are the members of the Route['view'] union in router.ts. */
function routeViews(): string[] {
  const src = readFileSync(join(ROOT, 'src/lib/router.ts'), 'utf8');
  const union = src.slice(src.indexOf('export interface Route'), src.indexOf('params: Record<string, string>'));
  return [...new Set([...union.matchAll(/'([a-z-]+)'/g)].map((m) => m[1]))];
}

describe('views.yaml', () => {
  it('everyRouteHasAnEntry', () => {
    const views = routeViews();
    expect(views.length).toBeGreaterThan(20);
    const listed = new Set(of('route').map((e) => e.view));
    expect(views.filter((v) => !listed.has(v)), 'route views with no entry').toEqual([]);
    // A route entry for a view that exists today names a real one; a new route names its phase.
    const stale = of('route').filter((e) => !e.added && !views.includes(e.view ?? ''));
    expect(stale.map((e) => e.id), 'route entries naming no view').toEqual([]);
  });

  it('everyNavItemHasAnEntry', () => {
    const keys = navGroups({ fleet: true, delivery: true, settings: true, auditLog: true }).flatMap((g) => g.items.map((i) => i.key));
    expect(keys.length).toBe(doc.numbers.after.navItems);
    const listed = new Set(of('nav').map((e) => e.nav));
    expect(keys.filter((k) => !listed.has(k)), 'sidebar items with no entry').toEqual([]);
    // A nav entry with no sidebar item says where it went.
    const stale = of('nav').filter((e) => !keys.includes(e.nav ?? '') && e.decision !== 'merge' && e.decision !== 'remove');
    expect(stale.map((e) => e.id), 'nav entries naming no sidebar item').toEqual([]);
  });

  // ROUTE_REGISTRY (routes.ts) is where a page reads its purpose: total over the views,
  // and naming the same mockup route and terminal and agent answer as this record.
  it('routeRegistryAgrees', () => {
    const views = routeViews();
    expect(views.filter((v) => !(v in ROUTE_REGISTRY)), 'views with no registry entry').toEqual([]);
    for (const v of views) {
      const r = ROUTE_REGISTRY[v as keyof typeof ROUTE_REGISTRY];
      expect(r.title && r.purpose, `${v} title and purpose`).toBeTruthy();
      const e = of('route').find((x) => x.view === v)!;
      expect([r.mockup, r.cli, r.mcp], `${v} against views.yaml ${e.id}`).toEqual([e.mockup, e.cli, e.mcp]);
    }
    // The sidebar lights the item the registry names, and only that one.
    const items = [...navGroups({ fleet: true, delivery: true, settings: true, auditLog: true }).flatMap((g) => g.items), ...legacyNav()];
    for (const v of views) {
      const lit = items.filter((i) => i.views.includes(v)).map((i) => i.key);
      expect(lit, `${v} lights`).toEqual(ROUTE_REGISTRY[v as keyof typeof ROUTE_REGISTRY].nav ? [ROUTE_REGISTRY[v as keyof typeof ROUTE_REGISTRY].nav] : []);
    }
  });

  it('everyRemovedEntryNamesADestination', () => {
    for (const e of entries.filter((x) => x.decision === 'remove' || x.decision === 'merge')) {
      expect(e.destination, `${e.id} names no destination`).toBeTruthy();
      const into = byId.get(e.into ?? '');
      expect(into, `${e.id} goes into ${e.into}, which is no entry`).toBeDefined();
      expect(into!.decision, `${e.id} goes into ${e.into}, which is removed too`).not.toBe('remove');
    }
  });

  it('everyEntryNamesCliMcpOrReason', () => {
    const bare = entries.filter((e) => !(e.cli && e.mcp) && !e.reason);
    expect(bare.map((e) => e.id), 'entries with neither a CLI and MCP equivalent nor a reason').toEqual([]);
  });

  it('decisionsAreClosedSet', () => {
    const PERSONAS = ['service-owner', 'approver', 'platform-engineer', 'any'];
    expect(new Set(entries.map((e) => e.id)).size, 'duplicate ids').toBe(entries.length);
    for (const e of entries) {
      expect(['route', 'nav', 'block'], `${e.id} kind`).toContain(e.kind);
      expect(['keep', 'merge', 'collapse', 'remove'], `${e.id} decision`).toContain(e.decision);
      expect(['keep', 'collapse'], `${e.id} withPortal`).toContain(e.withPortal);
      expect(e.page && e.question && e.destination, `${e.id} page, question or destination`).toBeTruthy();
      expect(e.mockup, `${e.id} mockup`).toMatch(/^#\//);
      expect(e.users.length, `${e.id} users`).toBeGreaterThan(0);
      for (const u of e.users) expect(PERSONAS, `${e.id} user`).toContain(u);
      for (const d of e.duplicates ?? []) expect(byId.has(d), `${e.id} duplicates ${d}, which is no entry`).toBe(true);
    }
  });

  it('records the before numbers', () => {
    const b = doc.numbers.before;
    expect(b.views).toBe(26);
    expect(doc.numbers.after.views).toBe(routeViews().length);
    for (const p of ['overview', 'services', 'service', 'revision', 'owners', 'owner', 'changes', 'delivery-inbox', 'metrics']) {
      expect(b.pages[p]?.blocks, `numbers.before.pages.${p}`).toBeGreaterThan(0);
      expect(b.pages[p].aboveFold, `numbers.before.pages.${p}.aboveFold`).toBeGreaterThan(0);
    }
  });
});
