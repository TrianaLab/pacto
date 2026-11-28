/**
 * Component tests for the product Sources list page (the Owners list folded into Home,
 * #600 P23). It consumes /api/fleet/entities (kinds=source) through the SDK facade
 * — never a FleetSnapshot reconstruction — with search / health filters and stable
 * backend pagination kept in the URL.
 */
import { asSelect } from '../testkit.svelte.ts';
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entitiesFn, providersFn } = vi.hoisted(() => ({ entitiesFn: vi.fn(), providersFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: {
    fleetEntities: (...a: unknown[]) => entitiesFn(...a),
    fleetProviders: (...a: unknown[]) => providersFn(...a),
    fleetClusters: () => Promise.resolve(null),
  } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetSourcesView from './FleetSourcesView.svelte';

// Data sources mounts the Detected providers block: every test gets a two-row answer.
providersFn.mockResolvedValue({
  meta: { schemaVersion: 'pacto.dev/fleet-product/v1', completeness: 'complete', sources: [{ id: 'k8s', kind: 'kubernetes', status: 'available' }] },
  total: 2, kubernetesSources: 1, notRead: [], notReadTotal: 0,
  providers: [
    { id: 'pacto-crd', source: 'k8s', name: 'Pacto CRD', evidence: 'served (pacto.trianalab.io/v1)', usedFor: ['declared-targets'], status: 'available' },
    { id: 'kubernetes-workloads', source: 'k8s', name: 'Kubernetes workloads', evidence: '2 Deployments', usedFor: ['inferred-services'], status: 'available' },
  ],
});

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
function listResp(entities: any[], opts: { total?: number; offset?: number; nextOffset?: number; aggregate?: any } = {}): any {
  const total = opts.total ?? entities.length;
  return {
    meta: { schemaVersion: 'pacto.dev/fleet-product/v1', completeness: 'complete', sources: [] },
    total, count: entities.length, offset: opts.offset ?? 0, limit: 25,
    truncated: opts.nextOffset != null, nextOffset: opts.nextOffset, entities,
    aggregate: opts.aggregate,
  };
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- Svelte components have no declaration files here
// The source list sits behind Search / table view (#600 P31): open it.
const openSources = (t: HTMLElement) => { const b = t.querySelector('[data-testid="sources-table"] > button[aria-expanded="false"]') as HTMLButtonElement | null; b?.click(); flushSync(); };

function mountView(Comp: any, props: Record<string, unknown> = {}) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(Comp, { target, props: { refreshTick: 0, ...props } });
  return { target, component };
}

describe('FleetSourcesView (G)', () => {
  beforeEach(() => { entitiesFn.mockReset(); location.hash = ''; });

  it('mounts the Detected providers block once', async () => {
    providersFn.mockClear();
    entitiesFn.mockResolvedValue(listResp([
      { kind: 'source', key: 'kubernetes', label: 'kubernetes', status: 'available', href: '/fleet/sources/kubernetes' },
    ], { total: 1 }));
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="provider-row"]')).toHaveLength(2));
    expect(target.querySelectorAll('[data-testid="detected-providers"]')).toHaveLength(1);
    expect(providersFn).toHaveBeenCalledTimes(1);
    // The inventory has its own heading, so it never reads as part of the providers.
    const h2s = [...target.querySelectorAll('h2')].map((h) => h.textContent?.trim());
    expect(h2s.indexOf('All data sources')).toBe(h2s.indexOf('Detected providers') + 1);
    const inventory = target.querySelector('[data-testid="sources-inventory-title"]') as HTMLElement;
    expect(inventory.compareDocumentPosition(target.querySelector('.lv-filters')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    unmount(component); document.body.removeChild(target);
  });

  it('renders the Connect an agent line from installation.mcp, right after Detected providers', async () => {
    entitiesFn.mockResolvedValue(listResp([], { total: 0 }));
    const { target, component } = mountView(FleetSourcesView, { mcp: { served: true, source: 'this dashboard, at /mcp' } });
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('[data-testid="connect-agent"]')).toBeTruthy());
    const line = target.querySelector('[data-testid="connect-agent"]')!;
    // No token sign-in in this session, so the line carries the host's own text.
    expect(line.querySelector('[data-testid="connect-agent-source"]')?.textContent).toBe('this dashboard, at /mcp');
    expect(target.querySelector('[data-testid="detected-providers"]')!.compareDocumentPosition(line) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    unmount(component); document.body.removeChild(target);
  });

  it('renders no Connect an agent line without installation.mcp', async () => {
    entitiesFn.mockResolvedValue(listResp([], { total: 0 }));
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('[data-testid="detected-providers"]')).toBeTruthy());
    expect(target.querySelector('[data-testid="connect-agent"]')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });

  it('consumes entities?kinds=source and lists sources with status', async () => {
    entitiesFn.mockResolvedValue(listResp([
      { kind: 'source', key: 'kubernetes', label: 'kubernetes', status: 'available', href: '/fleet/sources/kubernetes' },
    ], { total: 1 }));
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('.lv-item')).toBeTruthy());
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['source'], limit: 25 }));
    unmount(component); document.body.removeChild(target);
  });

  it('the health filter uses the backend sourceHealth param and lives in the URL', async () => {
    entitiesFn.mockResolvedValue(listResp([{ kind: 'source', key: 'kubernetes', label: 'kubernetes', href: '/fleet/sources/kubernetes' }], { total: 1 }));
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('.lv-item')).toBeTruthy());
    const sel = asSelect(target.querySelector('[data-listbox]'));
    sel.value = 'unavailable';
    expect(location.hash).toBe('#/fleet/sources?sourceHealth=unavailable');
    unmount(component); document.body.removeChild(target);
  });

  // The overview's "Incomplete sources" tile opens this list with sourceHealth=incomplete.
  it('names the incomplete filter Incomplete in its chip and its select', async () => {
    entitiesFn.mockResolvedValue(listResp([{ kind: 'source', key: 'kubernetes', label: 'kubernetes', href: '/fleet/sources/kubernetes' }], { total: 1 }));
    const { target, component } = mountView(FleetSourcesView, { sourceHealth: 'incomplete' });
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('.lv-item')).toBeTruthy());
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ sourceHealth: 'incomplete' }));
    expect(target.textContent).toContain('Incomplete');
    expect(asSelect(target.querySelector('[data-listbox]')).value).toBe('incomplete');
    unmount(component); document.body.removeChild(target);
  });

  // SECTION 10: the search + health filter + paged list is the accepted base and is
  // NOT redesigned here. The one thing it could not answer is how many sources are in
  // each state before you go looking, which is exactly the question that decides
  // whether to open the filter at all. So: one line, backend-authoritative, and every
  // bucket is the filter that selects it.
  const sourceRows = (n: number) => Array.from({ length: n }, (_, i) => (
    { kind: 'source', key: `src-${i}`, label: `src-${i}`, href: `/fleet/sources/src-${i}` }));

  // The state bar's legend: "<label> <count>" per bucket, each a link to its filter.
  const legend = (tally: HTMLElement) => Array.from(tally.querySelectorAll('.dist-item a'))
    .map((a) => `${a.querySelector('.dist-label')?.textContent} ${a.querySelector('.dist-value')?.textContent}`);

  // The bar sums sourceCounts, which leaves out an advisory source that is not
  // available; it is named under the bar so the header's total reconciles.
  it('names the advisory sources the state bar does not count', async () => {
    const resp = listResp(sourceRows(3), { total: 3 });
    resp.meta.sourceCounts = { total: 2, available: 1, partial: 1, stale: 0, unavailable: 0 };
    resp.meta.sources = [{ id: 'mesh', status: 'partial', advisory: true }, { id: 'oci', status: 'partial' }, { id: 'hints', status: 'available', advisory: true }];
    entitiesFn.mockResolvedValue(resp);
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('[data-testid="source-untallied"]')).toBeTruthy());
    const note = target.querySelector('[data-testid="source-untallied"]') as HTMLElement;
    expect(note.textContent?.replace(/\s+/g, ' ')).toContain('1 advisory source not counted: mesh');
    expect(note.querySelector('a')?.getAttribute('href')).toBe('#/fleet/sources/mesh');
    unmount(component); document.body.removeChild(target);
  });

  // The diagram draws every kind once, with all its instances, from meta.sources.
  it('draws each source kind once on the map, with its instances', async () => {
    const resp = listResp([{ kind: 'source', key: 'mesh', label: 'mesh', href: '/fleet/sources/mesh', status: 'partial' }], { total: 1 });
    resp.meta.sources = [{ id: 'eu', kind: 'kubernetes', status: 'available' }, { id: 'us', kind: 'kubernetes', status: 'partial' }, { id: 'mesh', kind: 'mesh', status: 'partial', advisory: true }];
    entitiesFn.mockResolvedValue(resp);
    location.hash = '#/fleet/sources'; window.dispatchEvent(new HashChangeEvent('hashchange'));
    const { target, component } = mountView(FleetSourcesView);
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="source-map-node"]')).toHaveLength(2));
    const [k8s, mesh] = Array.from(target.querySelectorAll('[data-testid="source-map-node"]'));
    expect(k8s.textContent).toContain('2 Kubernetes clusters');
    expect(k8s.getAttribute('href')).toBe('#/fleet/sources?focus=kind%3Akubernetes');
    expect(mesh.textContent).toContain('1 partial');
    unmount(component); document.body.removeChild(target);
  });

  it('summarises source health over the complete population, with each bucket as its filter', async () => {
    const resp = listResp(sourceRows(25), { total: 60, nextOffset: 25 });
    resp.meta.sourceCounts = { total: 60, available: 50, partial: 4, stale: 5, unavailable: 1 };
    entitiesFn.mockResolvedValue(resp);
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('[data-testid="source-tally"] .dist-item')).toBeTruthy());
    const tally = target.querySelector('[data-testid="source-tally"]') as HTMLElement;
    // Worst first, and about all 60 -- not the 25 rows on this page.
    expect(legend(tally)).toEqual(['Unavailable 1', 'Stale 5', 'Partial 4', 'Current 50']);
    expect(Array.from(tally.querySelectorAll('.dist-item a')).map((a) => a.getAttribute('href'))).toEqual([
      '#/fleet/sources?sourceHealth=unavailable',
      '#/fleet/sources?sourceHealth=stale',
      '#/fleet/sources?sourceHealth=partial',
      '#/fleet/sources?sourceHealth=available',
    ]);
    unmount(component); document.body.removeChild(target);
  });

  it('stays true, and marks which bucket you are in, while a filter is on', async () => {
    location.hash = '#/fleet/sources?sourceHealth=stale';
    const resp = listResp(sourceRows(5), { total: 5 });
    resp.meta.sourceCounts = { total: 60, available: 50, partial: 4, stale: 5, unavailable: 1 };
    entitiesFn.mockResolvedValue(resp);
    const { target, component } = mountView(FleetSourcesView, { sourceHealth: 'stale' });
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('[data-testid="source-tally"] .dist-item')).toBeTruthy());
    const tally = target.querySelector('[data-testid="source-tally"]') as HTMLElement;
    // The filtered page shows 5 rows; the bar still describes all 60 sources.
    expect(legend(tally)).toContain('Current 50');
    const current = tally.querySelector('a[aria-current="true"]') as HTMLAnchorElement;
    expect(current.querySelector('.dist-label')?.textContent).toBe('Stale');
    unmount(component); document.body.removeChild(target);
  });

  it('offers no filter link for a health state the backend cannot be asked about', async () => {
    // total 60 against 59 classified: one source reported a status with no bucket. It
    // is drawn as its own unclassified slice rather than folded into "Current", and it
    // is NOT a link, because sourceHealth= has no value that would select it.
    const resp = listResp(sourceRows(25), { total: 60, nextOffset: 25 });
    resp.meta.sourceCounts = { total: 60, available: 59 };
    entitiesFn.mockResolvedValue(resp);
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('[data-testid="source-tally"] .dist-item')).toBeTruthy());
    const tally = target.querySelector('[data-testid="source-tally"]') as HTMLElement;
    expect(tally.textContent).toContain('Unclassified');
    expect(legend(tally)).toContain('Current 59');
    expect(Array.from(tally.querySelectorAll('.dist-item:not(:has(a)) .dist-label')).map((e) => e.textContent)).toContain('Unclassified');
    unmount(component); document.body.removeChild(target);
  });

  // ONE RENDERED PAGE, ONE POPULATION.
  //
  // This is the page that shows both answers at once: the tally is computed from
  // meta.sourceCounts and the caveat above the list from the snapshot's knowledge. If
  // the knowledge is derived by counting meta.sources -- which the backend caps at 50
  // and sorts least-healthy-first -- then a fleet with 60 sources down renders "60
  // unavailable" and "50 data sources are unavailable" in the same viewport, and a
  // reader has no way to tell which number is the fleet's.
  //
  // The unit tests prove the function; only mounting the real view proves the two
  // numbers on the page come from the same place.
  it('the tally and the caveat above it cannot report different outages', async () => {
    const resp = listResp(sourceRows(25), { total: 61, nextOffset: 25 });
    resp.meta.completeness = 'partial';
    // What the backend had room for: the 50 worst, all down. The one healthy source
    // did not make the cut, and neither did ten of the outages.
    resp.meta.sources = Array.from({ length: 50 }, (_, i) => ({ id: `src-${i}`, status: 'unavailable' }));
    resp.meta.sourcesTruncated = true;
    resp.meta.sourceCounts = { total: 61, available: 1, partial: 0, stale: 0, unavailable: 60 };
    entitiesFn.mockResolvedValue(resp);
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('[data-testid="source-tally"]')).toBeTruthy());

    const tally = target.querySelector('[data-testid="source-tally"]') as HTMLElement;
    await vi.waitFor(() => expect(tally.querySelector('.dist-item')).toBeTruthy());
    expect(legend(tally)).toEqual(['Unavailable 60', 'Current 1']);

    const banner = target.querySelector('.knowledge') as HTMLElement;
    const caveat = (banner.textContent ?? '').replace(/\s+/g, ' ').trim();
    expect(caveat).toBe('The fleet snapshot is missing data. 60 data sources are unavailable, so this list may be incomplete.');
    // The size of the preview is nowhere on the page, in either sentence.
    expect(caveat).not.toContain('50');
    expect(tally.textContent).not.toContain('50');
    // ...and the severity is read off the same population: an outage, not a warning.
    expect(banner.className).toContain('tone-err');
    unmount(component); document.body.removeChild(target);
  });

  it('says nothing at all when the backend sent no tally', async () => {
    // An older server, or a snapshot with no sources: a summary line reading
    // "Across every data source: ." is worse than no summary line.
    entitiesFn.mockResolvedValue(listResp(sourceRows(2)));
    const { target, component } = mountView(FleetSourcesView);
    openSources(target);
    await vi.waitFor(() => expect(target.querySelector('.lv-item')).toBeTruthy());
    expect(target.querySelector('[data-testid="source-tally"]')).toBeNull();
    unmount(component); document.body.removeChild(target);
  });
});
