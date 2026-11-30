/**
 * Component tests for FleetServicesView.svelte — the product Services list (C / A3).
 * The list consumes /api/fleet/entities?kinds=service through the SDK facade (never
 * the legacy /api/services list or a FleetSnapshot reconstruction), shows
 * domain-qualified identity, keeps filters and the page offset in the URL, pages
 * through the backend metadata, and distinguishes filtered-empty / empty-fleet /
 * incomplete-knowledge states. `api` is mocked so only /api/fleet/entities is used.
 */
import { asSelect } from '../testkit.svelte.ts';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { fleetServicesUrl } from '../lib/router.ts';

const { entitiesFn } = vi.hoisted(() => ({ entitiesFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetServicesView from './ServiceList.svelte';
// @ts-expect-error — a raw import has no declaration file
import viewSource from './ServiceList.svelte?raw';

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
function listResp(entities: any[], opts: { total?: number; offset?: number; limit?: number; nextOffset?: number; partial?: boolean; aggregate?: any } = {}): any {
  const total = opts.total ?? entities.length;
  const offset = opts.offset ?? 0;
  return {
    meta: {
      schemaVersion: 'pacto.dev/fleet-product/v1',
      completeness: opts.partial ? 'partial' : 'complete',
      sources: opts.partial ? [{ id: 'k8s', kind: 'kubernetes', status: 'unavailable' }] : [],
    },
    total, count: entities.length, offset, limit: opts.limit ?? 25,
    truncated: opts.nextOffset != null, nextOffset: opts.nextOffset, entities,
    // The backend aggregate over every service matching the filters, paging excluded.
    // Absent by default so the tests that are not about the inventory keep it off screen.
    aggregate: opts.aggregate,
  };
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
function svc(domain: string): any {
  return { kind: 'service', key: `${domain}/payments`, label: 'payments', domain, href: `/fleet/services/${encodeURIComponent(`${domain}/payments`)}`, status: 'Compliant' };
}

// The list lives on Home: the URL carries its filters, as App passes them as props.
function mountView(props: Record<string, unknown> = {}) {
  const { offset, limit, sort, ...filters } = props as Record<string, string>;
  location.hash = fleetServicesUrl({ ...filters, offset: Number(offset) || 0, limit: Number(limit) || 0, sort });
  window.dispatchEvent(new HashChangeEvent('hashchange'));
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(FleetServicesView, { target, props: { refreshTick: 0, open: true, ...props } });
  return { target, component };
}

const rows = (t: HTMLElement) => Array.from(t.querySelectorAll('.sv-item'));

describe('ServiceList — product Services list (C / A3)', () => {
  beforeEach(() => { entitiesFn.mockReset(); location.hash = ''; });

  it('consumes /api/fleet/entities with kinds=service and shows domain-qualified identity', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a'), svc('domain-b')], { total: 2 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(2));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], limit: 25 }));
    // same-named services stay distinguishable by domain
    expect(rows(target)[0].textContent).toContain('registry domain-a');
    expect(rows(target)[1].textContent).toContain('registry domain-b');
    unmount(component); document.body.removeChild(target);
  });

  it('rows navigate through the canonical ProductRef href', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const a = rows(target)[0].querySelector('a.entity-link') as HTMLAnchorElement;
    expect(a.getAttribute('href')).toBe('#/fleet/services/domain-a%2Fpayments');
    unmount(component); document.body.removeChild(target);
  });

  it('the status filter uses the backend query param and lives in the URL (resetting the page)', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1, offset: 25 }));
    const { target, component } = mountView({ offset: '25' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const sel = asSelect(target.querySelector('button[aria-label=\"Filter by compliance status\"]'));
    sel.value = 'NonCompliant';
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&status=NonCompliant'); // offset reset to page 1
    unmount(component); document.body.removeChild(target);
  });

  // Who owns it and whether ownership is declared at all are different questions, and
  // they compose: picking a state must not disturb the owner name already committed.
  it('the ownership-state filter is its own backend param and composes with owner', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView({ owner: 'team-a' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const sel = asSelect(target.querySelector('button[aria-label=\"Filter by declared ownership\"]'));
    expect(Array.from(sel.options).map((o) => o.value))
      .toEqual(['', 'conflicting', 'unowned', 'unknown', 'consistent', 'unidentified']);
    sel.value = 'conflicting';
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&owner=team-a&ownership=conflicting');
    unmount(component); document.body.removeChild(target);
  });

  it('shows an ownership-state chip in its legend wording, not the wire value', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView({ ownership: 'conflicting' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(target.querySelector('.chip')?.textContent).toContain('Owners disagree');
    unmount(component); document.body.removeChild(target);
  });

  it('the owner filter navigates with the backend query param', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const ownerInput = target.querySelector('input[aria-label="Filter by owner"]') as HTMLInputElement;
    ownerInput.value = 'team-a';
    ownerInput.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&owner=team-a');
    unmount(component); document.body.removeChild(target);
  });

  it('the search box commits on submit into the URL', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const search = target.querySelector('input[type="search"]') as HTMLInputElement;
    search.value = 'pay';
    search.dispatchEvent(new Event('input', { bubbles: true })); // sync bind:value
    flushSync();
    (target.querySelector('form.sv-search') as HTMLFormElement).dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&text=pay');
    unmount(component); document.body.removeChild(target);
  });

  it('paginates through the backend metadata (Next carries the next offset)', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 60, offset: 0, nextOffset: 25 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="svc-range"]')?.textContent).toBe('Showing 1–25 of 60 services'));
    expect((target.querySelector('[data-testid="svc-next"]') as HTMLAnchorElement).getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&soffset=25');
    expect(target.querySelector('[data-testid="svc-prev"]')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });

  it('distinguishes filtered-empty from empty-fleet from incomplete-knowledge', async () => {
    // filtered-empty
    entitiesFn.mockResolvedValue(listResp([], { total: 0 }));
    let m = mountView({ status: 'NonCompliant' });
    await vi.waitFor(() => expect(m.target.textContent).toMatch(/no matching services/i));
    expect(m.target.querySelector('.ps-btn')?.textContent).toMatch(/clear filters/i);
    unmount(m.component); document.body.removeChild(m.target);

    // empty-fleet (no filter, complete knowledge)
    entitiesFn.mockResolvedValue(listResp([], { total: 0 }));
    m = mountView();
    await vi.waitFor(() => expect(m.target.textContent).toMatch(/no services yet/i));
    expect(m.target.textContent).not.toMatch(/so more may exist/i);
    unmount(m.component); document.body.removeChild(m.target);

    // incomplete knowledge (no filter, a source unavailable)
    entitiesFn.mockResolvedValue(listResp([], { total: 0, partial: true }));
    m = mountView();
    await vi.waitFor(() => expect(m.target.textContent).toMatch(/no services known/i));
    expect(m.target.textContent).toMatch(/so more may exist/i);
    unmount(m.component); document.body.removeChild(m.target);
  });

  it('issues exactly ONE initial request (no onMount + effect double-fire) [requirement E]', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    // Let any further scheduled effects settle, then assert a single backend call.
    flushSync();
    await Promise.resolve();
    expect(entitiesFn).toHaveBeenCalledTimes(1);
    unmount(component); document.body.removeChild(target);
  });

  it('filtered-empty UNDER incomplete knowledge shows BOTH facts, never hiding either [requirement D]', async () => {
    entitiesFn.mockResolvedValue(listResp([], { total: 0, partial: true }));
    const { target, component } = mountView({ status: 'NonCompliant' });
    await vi.waitFor(() => expect(target.textContent).toMatch(/no matching services/i));
    const text = target.textContent || '';
    expect(text).toMatch(/no matching services/i);       // the filter matched nothing
    expect(text).toMatch(/this list may be incomplete/i); // AND knowledge is incomplete
    unmount(component); document.body.removeChild(target);
  });

  /**
   * The inventory (requirement A / section 10). This page used to tally the 25 rendered rows:
   * honest about its scope in a caption and still the wrong chart to draw, because page
   * 1 of a 40-service fleet is a sample nobody chose. The aggregate is the backend's,
   * over every service the SAME filters select, with paging excluded.
   */
  const AGG = {
    matched: 40, services: 40,
    serviceCompliance: { compliant: 20, nonCompliant: 5, unknown: 3, notEvaluated: 12 },
    ownership: { consistent: 30, conflicting: 2, unowned: 8 },
    byOwner: [
      { key: 'team:team-a', label: 'team-a', kind: 'team', services: 18, targets: 40 },
      { key: 'team:team-b', label: 'team-b', kind: 'team', services: 12, targets: 9 },
    ],
    beyondRanking: 4, unidentifiedOwnership: 0, rankedOwners: 5, distinctOwners: 5,
  };
  const dist = (t: HTMLElement, title: string) =>
    Array.from(t.querySelectorAll('.sv-inv-grid .dist')).find((f) => f.querySelector('.dist-title')?.textContent === title) as HTMLElement;

  it('charts the backend aggregate over the whole matching population, not the page', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('a'), svc('b')], { total: 40, aggregate: AGG }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(2));

    // The posture column draws the compliance tally; its rows carry count and share.
    // The figure loads lazily, so under a busy test run it can land after the rows.
    await vi.waitFor(() => expect(target.querySelector('[data-testid="posture-figure"]')).toBeTruthy());
    const fig = target.querySelector('[data-testid="posture-figure"]') as HTMLElement;
    expect(Array.from(fig.querySelectorAll('.prow')).filter((r) => r.querySelector('.prow-n b')?.textContent !== '0').map((r) => [
      r.querySelector('.prow-l')?.textContent, r.querySelector('.prow-n')?.textContent,
    ])).toEqual([['Not compliant', '5 · 13%'], ['Unknown', '3 · 8%'], ['Compliant', '20 · 50%'], ['Not evaluated', '12 · 30%']]);
    // Empty strata keep their row and draw nothing; 40 matching services, 2 on screen.
    expect(fig.querySelectorAll('.pc').length).toBe(4);
    expect(fig.querySelector('figcaption')?.textContent).toContain('All 40 services');
    // Every bucket drills into the same list, narrowed by that status.
    expect(Array.from(fig.querySelectorAll('.prow a')).map((a) => a.getAttribute('href'))[2]).toBe('#/fleet?groupBy=domain&showing=all&fold=services&status=Compliant');
    unmount(component); document.body.removeChild(target);
  });

  it('says the aggregate follows the filters, and its buckets narrow the same query', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('a')], { total: 40, aggregate: { ...AGG, matched: 7, services: 7 } }));
    const { target, component } = mountView({ owner: 'team-a' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(target.querySelector('#sv-inv-h')?.textContent).toBe('What these filters select');
    const ownership = dist(target, 'Declared ownership');
    expect(ownership.querySelector('.dist-scope')?.textContent).toBe('All 7 matching services, across every page.');
    expect(Array.from(ownership.querySelectorAll('.dist-legend .dist-label')).map((n) => n.textContent))
      .toEqual(['Owners disagree', 'No declared owner', 'One declared owner']);
    // The owner filter survives the click; it is narrowed, not replaced.
    expect(ownership.querySelectorAll('.dist-legend a')[2]?.getAttribute('href'))
      .toBe('#/fleet?groupBy=domain&showing=all&fold=services&owner=team-a&ownership=consistent');
    unmount(component); document.body.removeChild(target);
  });

  /**
   * The owner ranking is a RANKING, not a partition: unowned and conflicting services
   * have no single owner to rank under and appear in no row. A page that let the reader
   * read the rows as a breakdown would quietly lose them.
   */
  it('says the owner ranking is a ranking, and what it leaves out', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('a')], { total: 40, aggregate: AGG }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const bars = Array.from(target.querySelectorAll('.sv-inv-grid .hbars'));
    const services = bars[0], targets = bars[1];
    expect(services.querySelector('.hb-title')?.textContent).toBe('Services per owner');
    expect(Array.from(services.querySelectorAll('.hb-row')).map((n) => [
      n.querySelector('.hb-label')?.textContent, n.querySelector('.hb-value')?.textContent,
    ])).toEqual([['team-a', '18 services'], ['team-b', '12 services']]);
    const note = services.querySelector('.hb-scope')?.textContent || '';
    expect(note).toContain('Top 2 of 5 named owners by service count.');
    expect(note).toContain('The remaining 3 of 5 owners account for 4 more services.');
    expect(note).toContain('Services with no declared owner, or whose owners disagree, appear in no row here.');
    // A row counts team-a's CONSISTENTLY owned services, so its destination carries
    // ownership too: ownerKey=team-a alone also selects what team-a co-owns, which is a
    // longer list than the bar the reader clicked. And it is ownerKey, the exact owner,
    // not the free-text owner search that would also pull in team-a-platform.
    expect(services.querySelector('.hb-row a')?.getAttribute('href'))
      .toBe('#/fleet?groupBy=domain&showing=all&fold=services&ownerKey=team%3Ateam-a&ownership=consistent');
    expect(targets.querySelector('.hb-row a')?.getAttribute('href'))
      .toBe('#/fleet?groupBy=domain&showing=all&fold=services&ownerKey=team%3Ateam-a&ownership=consistent');
    // Targets per owner keeps the service-count order and says so, rather than
    // re-sorting a top-N-by-services list and presenting it as a target ranking.
    expect(Array.from(targets.querySelectorAll('.hb-label')).map((n) => n.textContent)).toEqual(['team-a', 'team-b']);
    expect(targets.querySelector('.hb-scope')?.textContent)
      .toBe('Same owners, in the same order as above (by service count).');
    unmount(component); document.body.removeChild(target);
  });

  /**
   * The two distributions describe the whole selection and stay on the page; the two
   * per-owner rankings answer the follow-up and cost ten touch-sized rows each, so they
   * sit behind the shared disclosure. Open, the four figures put the service list two
   * and a half screens down on a phone -- on the page a reader opens to find a service.
   */
  it('keeps the distributions in view and the per-owner rankings one disclosure away', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('a')], { total: 40, aggregate: AGG }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const more = target.querySelector('.sv-inv-more') as HTMLDetailsElement;
    expect(more.open).toBe(false);
    // Named, counted, and nothing deleted: both rankings are inside it.
    expect(more.querySelector('summary')?.textContent?.replace(/\s+/g, ' ').trim())
      .toContain('Per-owner breakdown 5 named owners');
    expect(Array.from(more.querySelectorAll('.hb-title')).map((n) => n.textContent))
      .toEqual(['Services per owner', 'Operational targets per owner']);
    // And the distributions are NOT behind it.
    expect(Array.from(target.querySelectorAll('.sv-inventory > .sv-inv-grid .dist-title')).map((n) => n.textContent))
      .toEqual(['Declared ownership']);
    expect(target.querySelector('[data-testid="posture-figure"]')).toBeTruthy();
    unmount(component); document.body.removeChild(target);
  });

  it('draws no inventory when the filters select nothing to aggregate', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('a')], { total: 1, aggregate: { ...AGG, matched: 0, services: 0 } }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(target.querySelector('.sv-inventory')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });

  it('Clear filters returns to the unfiltered first page', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView({ owner: 'team-a', status: 'NonCompliant', offset: '25' });
    await vi.waitFor(() => expect(target.querySelector('.chip')).toBeTruthy());
    (target.querySelector('.chip-clear') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    unmount(component); document.body.removeChild(target);
  });
});

/**
 * Owner SEARCH and owner IDENTITY are two different questions and the product asks
 * them with two different parameters. The counterexample this pins down: owners
 * `team-a` and `team-a-platform` both exist, so a canonical action carrying the
 * free-text `owner=team-a` would land on a list holding services `team-a` does not
 * own. Canonical actions carry `ownerKey` (exact); the box the user types in keeps
 * carrying `owner` (substring over team, DRI and contacts), because losing generous
 * search would be a worse product than the bug.
 */
describe('ServiceList — owner search vs owner identity', () => {
  beforeEach(() => { entitiesFn.mockReset(); location.hash = ''; });

  // Owner suggestions and the service list share the mocked Entities endpoint; the
  // owner query is the one asking for kind `owner`.
  function twoCollidingOwners() {
    entitiesFn.mockImplementation((q: { kinds?: string[] }) => Promise.resolve(
      q.kinds?.[0] === 'owner'
        ? listResp([
          { kind: 'owner', key: 'team:team-a', label: 'team-a', secondary: 'Team', href: '/fleet/owners/team:team-a' },
          { kind: 'owner', key: 'team:team-a-platform', label: 'team-a-platform', secondary: 'Team', href: '/fleet/owners/team:team-a-platform' },
        ], { total: 2 })
        : listResp([svc('domain-a')], { total: 1 }),
    ));
  }

  it('picking an owner suggestion commits the exact owner, and blur does not downgrade it', async () => {
    twoCollidingOwners();
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const box = target.querySelector('input[aria-label="Filter by owner"]') as HTMLInputElement;
    box.value = 'team-a';
    box.dispatchEvent(new Event('input', { bubbles: true }));
    const opts = await vi.waitFor(() => {
      const found = Array.from(target.querySelectorAll('[data-testid="svc-owner-option"]'));
      expect(found.length).toBe(2);
      return found as HTMLElement[];
    });
    // The fuzzy suggestion list legitimately offers both; choosing one means THAT one.
    (opts[0] as HTMLButtonElement).click();
    flushSync();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&ownerKey=team%3Ateam-a');
    // The browser fires `change` on blur right after a pick, carrying the adopted
    // label. That must not re-read the exact choice as a substring search.
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&ownerKey=team%3Ateam-a');
    unmount(component); document.body.removeChild(target);
  });

  it('typing an owner keeps the generous search, and replaces an exact owner rather than adding to it', async () => {
    twoCollidingOwners();
    const { target, component } = mountView({ ownerKey: 'team:team-a' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const box = target.querySelector('input[aria-label="Filter by owner"]') as HTMLInputElement;
    // Arriving with an exact owner, the box shows the NAME -- the filter in force is
    // legible, and `team:team-a` is a transport encoding, not something to type at.
    expect(box.value).toBe('team-a');
    box.value = 'team';
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&owner=team');
    unmount(component); document.body.removeChild(target);
  });

  it('sends both owner questions to the backend and labels their chips apart', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView({ owner: 'team', ownerKey: 'team:team-a' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ owner: 'team', ownerKey: 'team:team-a' }));
    // Two chips, distinguishable: a reader must be able to tell which one is loose.
    expect(Array.from(target.querySelectorAll('.chip')).map((c) => c.textContent?.replace(/\s+/g, ' ').trim()))
    // The exact-owner chip names the namespace as well as the name: the filter in force
    // is `team:team-a`, and a chip reading only "team-a" would not say which alice.
      .toEqual(['Owner: team-a (Team) ×', 'Owner search: team ×']);
    unmount(component); document.body.removeChild(target);
  });

  it('leaves golden paths out of the service list', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], template: 'exclude' }));
    unmount(component); document.body.removeChild(target);
  });

  it('lists the services created from a golden path, with a chip that removes the filter', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView({ createdFrom: 'ghcr.io/acme/http-service' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ createdFrom: 'ghcr.io/acme/http-service', template: 'exclude' }));
    const chip = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Created from')) as HTMLElement;
    expect(chip.textContent?.replace(/\s+/g, ' ').trim()).toBe('Created from: ghcr.io/acme/http-service ×');
    (chip.querySelector('button') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    unmount(component); document.body.removeChild(target);
  });

  it('picks the golden path a service was created from in a search over the golden paths, or none declared', async () => {
    vi.useFakeTimers();
    try {
      entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
      const { target, component } = mountView();
      await vi.waitFor(() => expect(rows(target).length).toBe(1));
      const box = target.querySelector('#svc-created') as HTMLInputElement;
      // Suggestions come from the golden paths only, as the reader types.
      box.value = 'http'; box.dispatchEvent(new Event('input', { bubbles: true }));
      await vi.advanceTimersByTimeAsync(300);
      expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ text: 'http', kinds: ['service'], template: 'only' }));
      // The words the chip uses commit the origin no path names.
      box.value = 'None declared'; box.dispatchEvent(new Event('input', { bubbles: true }));
      box.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
      flushSync();
      expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&createdFrom=%28none%29');
      unmount(component); document.body.removeChild(target);
    } finally { vi.useRealTimers(); }
  });

  it('lists the consumers of an offering from the URL, with a chip that removes the filter', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView({ consumes: 'postgresql', status: 'Compliant' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['service'], consumes: 'postgresql' }));
    const chip = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Consumes')) as HTMLElement;
    expect(chip.textContent?.replace(/\s+/g, ' ').trim()).toBe('Consumes: postgresql ×');
    (chip.querySelector('button') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&status=Compliant');
    unmount(component); document.body.removeChild(target);
  });

  it('narrows the consumers to a provisioning phase, and drops the phase with the offering', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView({ consumes: 'postgresql', phase: 'failed' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ consumes: 'postgresql', phase: 'failed' }));
    const chipText = (c: Element) => c.textContent?.replace(/\s+/g, ' ').trim();
    expect(Array.from(target.querySelectorAll('.chip')).map(chipText)).toEqual(['Consumes: postgresql ×', 'Provisioning phase: Failed ×']);
    const consumes = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Consumes')) as HTMLElement;
    (consumes.querySelector('button') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    unmount(component); document.body.removeChild(target);
  });

  it('the URL echo of a submit does not overwrite what was typed after it', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')]));
    const props = $state({ refreshTick: 0, text: '', open: true });
    location.hash = fleetServicesUrl();
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    const target = document.createElement('div');
    document.body.appendChild(target);
    const component = mount(FleetServicesView, { target, props });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const input = target.querySelector('[data-testid="svc-search"]') as HTMLInputElement;
    const type = (v: string) => { input.value = v; input.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };
    type('p');
    input.form!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&text=p');
    type('pa');
    props.text = 'p'; // the hashchange from the submit lands only now
    flushSync();
    expect(input.value).toBe('pa');
    props.text = 'q'; // a navigation the reader did not type still re-syncs the box
    flushSync();
    expect(input.value).toBe('q');
    unmount(component); document.body.removeChild(target);
  });
});

describe('ServiceList — order and page size', () => {
  it('asks the server for natural name order and keeps the order and page size in the URL', async () => {
    entitiesFn.mockReset();
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 60, offset: 0, limit: 50, nextOffset: 50 }));
    location.hash = fleetServicesUrl({ limit: 50, sort: 'health' });
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    const target = document.createElement('div');
    document.body.appendChild(target);
    const component = mount(FleetServicesView, { target, props: { refreshTick: 0, open: true, limit: '50', sort: 'health' } });
    await vi.waitFor(() => expect(entitiesFn).toHaveBeenCalled());
    expect(entitiesFn.mock.calls[0][0]).toMatchObject({ limit: 50, sort: 'health' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="svc-next"]')).not.toBeNull());
    expect(target.querySelector('[data-testid="svc-next"]')?.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&slimit=50&ssort=health&soffset=50');
    const order = asSelect(target.querySelector('[data-testid="svc-sort"]'));
    order.value = 'name';
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&slimit=50');
    unmount(component); document.body.removeChild(target);
  });
});

describe('ServiceList — inferred services (509-S1)', () => {
  beforeEach(() => { entitiesFn.mockReset(); location.hash = ''; });

  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
  const inferred: any = {
    kind: 'service', key: 'k8s:shop%2FDeployment%2Fcart', label: 'k8s:shop/Deployment/cart', declaration: 'inferred',
    scope: 'shop', secondary: 'Deployment', image: 'ghcr.io/acme/cart@sha256:0123456789abcdef', href: '/fleet/services/k8s%3Ashop%252FDeployment%252Fcart',
  };

  it('the declaration select writes the URL and the backend query', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const sel = asSelect(target.querySelector('button[aria-label=\"Filter by declaration\"]'));
    expect(Array.from(sel.options).map((o) => o.textContent)).toEqual(['All', 'Declared', 'Inferred']);
    sel.value = 'inferred';
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&declaration=inferred');
    unmount(component); document.body.removeChild(target);
    entitiesFn.mockResolvedValue(listResp([inferred], { total: 1 }));
    const again = mountView({ declaration: 'inferred' });
    await vi.waitFor(() => expect(rows(again.target).length).toBe(1));
    expect(entitiesFn).toHaveBeenLastCalledWith(expect.objectContaining({ kinds: ['service'], declaration: 'inferred' }));
    unmount(again.component); document.body.removeChild(again.target);
  });

  it('shows a declaration chip that its remove button and Clear drop', async () => {
    entitiesFn.mockResolvedValue(listResp([inferred], { total: 1 }));
    const { target, component } = mountView({ declaration: 'inferred', status: 'Unknown' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const chip = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Declaration')) as HTMLElement;
    expect(chip.textContent?.replace(/\s+/g, ' ').trim()).toBe('Declaration: Inferred ×');
    (chip.querySelector('button') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&status=Unknown');
    (target.querySelector('.chip-clear') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services');
    unmount(component); document.body.removeChild(target);
  });

  it('states nothing positive about a population of inferred services alone', async () => {
    entitiesFn.mockResolvedValue(listResp([inferred], { total: 3, aggregate: { matched: 3, services: 0, inferredServices: 3, serviceCompliance: {}, ownership: {} } }));
    const { target, component } = mountView({ declaration: 'inferred' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="services-answer"]')).not.toBeNull());
    const answer = target.querySelector('[data-testid="services-answer"]')?.textContent || '';
    expect(answer).toContain('3 inferred services: no contract Pacto read describes them');
    expect(target.textContent).not.toContain('Nothing failing');
    expect(target.textContent).not.toContain('Unclassified');
    expect(target.querySelector('.sv-inventory')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });

  it('divides the declared figures by the declared services, never the inferred ones', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a'), inferred], { total: 3, aggregate: {
      matched: 3, services: 1, inferredServices: 2, serviceCompliance: { compliant: 1 }, ownership: { consistent: 1 } } }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="services-answer"]')).not.toBeNull());
    expect(target.textContent).not.toContain('Unclassified');
    expect(target.textContent).toContain('All 1 service in the snapshot.');
    unmount(component); document.body.removeChild(target);
  });

  it('says a contract may describe a row whose declaration is unverified', async () => {
    entitiesFn.mockResolvedValue(listResp([{ ...inferred, declarationUnverified: true }], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const tip = rows(target)[0].querySelector('.prov-tip')?.textContent || '';
    expect(tip).toContain('so a contract may describe it');
    expect(tip).not.toContain('no contract describes');
    unmount(component); document.body.removeChild(target);
  });

  it('words a contributed row by its producer, never as a workload', async () => {
    const contributed = { kind: 'service', key: 'registry.example/pacto-inferred/acme-idp/ledger-sync', label: 'ledger-sync', declaration: 'inferred',
      secondary: 'registry.example/pacto-inferred/acme-idp', contributedBy: 'acme-idp' };
    entitiesFn.mockResolvedValue(listResp([contributed], { total: 1 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    const row = rows(target)[0] as HTMLElement;
    expect(row.classList.contains('sv-inferred')).toBe(true);
    expect(row.textContent).toContain('Contributed by acme-idp');
    expect(row.textContent).not.toContain('No image read');
    const tip = row.querySelector('.prov-tip')?.textContent || '';
    expect(tip).toContain('contributed by acme-idp');
    expect(tip).not.toContain('namespace');
    unmount(component); document.body.removeChild(target);
  });

  it('mutes an inferred row through the text token, with its mark and its image', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a'), inferred], { total: 2 }));
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(2));
    const [declared, row] = rows(target) as HTMLElement[];
    expect(declared.classList.contains('sv-inferred')).toBe(false);
    expect(declared.querySelector('.prov-mark')).toBeNull();
    expect(row.classList.contains('sv-inferred')).toBe(true);
    expect(row.querySelector('.prov-mark button')?.getAttribute('aria-label')).toBe('Inferred service: from its Deployment');
    const img = row.querySelector('.sv-image') as HTMLElement;
    expect(img.getAttribute('title')).toBe('ghcr.io/acme/cart@sha256:0123456789abcdef');
    expect(img.querySelector('bdi')?.textContent).toBe('ghcr.io/acme/cart@sha256:0123456');
    // The mark sits beside the link, never inside it (no button inside an anchor).
    expect(row.querySelector('a.entity-link .prov-mark')).toBeNull();
    // Muted by the text token and nothing else: a fade fails axe on text.
    const muted = (viewSource as string).split('\n').find((l: string) => l.includes('.sv-inferred') && l.includes('.ei-label'));
    expect(muted?.replace(/^[^{]*\{|\}\s*$/g, '').trim()).toBe('color: var(--c-text-3);');
    unmount(component); document.body.removeChild(target);
  });

  it('filters by group, names the group on its chip and under the image, and the chip clears it', async () => {
    const group = { rule: 'argocd', namespace: 'shop', name: 'shop', from: 'annotation argocd.argoproj.io/tracking-id', key: 'argocd/shop/shop', label: 'Argo CD Application shop/shop' };
    entitiesFn.mockResolvedValue(listResp([{ ...inferred, group }], { total: 1 }));
    const { target, component } = mountView({ declaration: 'inferred', group: 'argocd/shop/shop' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(entitiesFn).toHaveBeenLastCalledWith(expect.objectContaining({ declaration: 'inferred', group: 'argocd/shop/shop' }));
    const line = rows(target)[0].querySelector('.sv-group') as HTMLElement;
    expect(line.getAttribute('title')).toBe('Argo CD Application shop/shop');
    expect(line.querySelector('bdi')?.textContent).toBe('Argo CD Application shop/shop');
    const chip = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Group')) as HTMLElement;
    expect(chip.textContent?.replace(/\s+/g, ' ').trim()).toBe('Group: Argo CD Application shop/shop ×');
    (chip.querySelector('button') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&declaration=inferred');
    unmount(component); document.body.removeChild(target);
  });

  it('names a group chip by its key when no row carries it', async () => {
    entitiesFn.mockResolvedValue(listResp([], { total: 0 }));
    const { target, component } = mountView({ group: 'helm/shop/gone' });
    await vi.waitFor(() => expect(Array.from(target.querySelectorAll('.chip')).some((c) => c.textContent?.includes('Group'))).toBe(true));
    const chip = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Group')) as HTMLElement;
    expect(chip.textContent?.replace(/\s+/g, ' ').trim()).toBe('Group: helm/shop/gone ×');
    unmount(component); document.body.removeChild(target);
  });
  it('filters by cluster with two clusters, captions the hidden one and keeps the key on chip removal', async () => {
    const resp = listResp([svc('domain-a')], { total: 1 });
    resp.meta.clusters = [
      { id: 'uid-eu', name: 'eu-prod', status: 'available', targets: 1 },
      { id: 'uid-us', name: 'us-prod', status: 'available', access: 'no-access', targets: 0 },
    ];
    entitiesFn.mockResolvedValue(resp);
    const { target, component } = mountView({ cluster: 'uid-eu', status: 'Compliant' });
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(entitiesFn).toHaveBeenLastCalledWith(expect.objectContaining({ cluster: 'uid-eu' }));
    await vi.waitFor(() => expect(target.querySelector('[data-testid="cluster-caption"]')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('Showing 1 of 2 clusters (us-prod: no access)'));
    const chip = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Cluster')) as HTMLElement;
    expect(chip.textContent?.replace(/\s+/g, ' ').trim()).toBe('Cluster: eu-prod ×');
    const status = Array.from(target.querySelectorAll('.chip')).find((c) => c.textContent?.includes('Status')) as HTMLElement;
    (status.querySelector('button') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?groupBy=domain&showing=all&fold=services&cluster=uid-eu');
    unmount(component); document.body.removeChild(target);
  });

  it('shows no cluster filter with one cluster', async () => {
    const resp = listResp([svc('domain-a')], { total: 1 });
    resp.meta.clusters = [{ id: 'uid-eu', name: 'eu-prod', status: 'available', targets: 1 }];
    entitiesFn.mockResolvedValue(resp);
    const { target, component } = mountView();
    await vi.waitFor(() => expect(rows(target).length).toBe(1));
    expect(target.querySelector('[aria-label="Filter by cluster"]')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });
});

describe('ServiceList — Show filter and the fold on Home (#600 P24)', () => {
  beforeEach(() => { entitiesFn.mockReset(); location.hash = ''; });

  it('reads nothing while folded, and its title count follows the Show filter', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')], { total: 7 }));
    const { target, component } = mountView({ open: false });
    flushSync();
    expect(entitiesFn).not.toHaveBeenCalled();
    unmount(component); document.body.removeChild(target);

    const opened = mountView({ services: 'problems' });
    await vi.waitFor(() => expect(rows(opened.target).length).toBe(1));
    expect(entitiesFn).toHaveBeenLastCalledWith(expect.objectContaining({ kinds: ['service'], needsSomeone: true }));
    expect(opened.target.querySelector('[data-testid="service-list-fold"] .fold-meta')?.textContent).toBe('fine search over 7 services');
    unmount(opened.component); document.body.removeChild(opened.target);
  });

  it('maps Inferred and Linked with no Pacto to their server filters, and each choice is a link to page one', async () => {
    entitiesFn.mockResolvedValue(listResp([svc('domain-a')]));
    for (const [services, want] of [['inferred', { declaration: 'inferred' }], ['linked', { linked: true }]] as const) {
      const { target, component } = mountView({ services, offset: '25' });
      await vi.waitFor(() => expect(entitiesFn).toHaveBeenLastCalledWith(expect.objectContaining(want)));
      const seg = Array.from(target.querySelectorAll('[data-testid="services-show"] a'));
      expect(seg.map((a) => a.textContent?.trim())).toEqual(['Every service', 'Needs someone', 'Inferred', 'Linked with no Pacto']);
      expect(seg[1].getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&services=problems');
      unmount(component); document.body.removeChild(target);
    }
  });
});
