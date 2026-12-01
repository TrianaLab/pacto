/**
 * Component tests for the platform-offering list: one table row per service.offering
 * with its owners, lifecycle, availability, consumers, failed requests and observed
 * targets, its filters and order, and the sentence that says how to declare one.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entitiesFn } = vi.hoisted(() => ({ entitiesFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import FleetOfferingsView from './FleetOfferingsView.svelte';
import { formatDateTime } from '../lib/dateFormat.ts';

const meta = { schemaVersion: 'pacto.dev/fleet-product/v1', snapshotId: 'x', asOf: '2026-11-04T10:00:00Z', completeness: 'complete', sources: [] };
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
const listResp = (entities: any[], m: any = meta): any => ({ meta: m, total: entities.length, count: entities.length, offset: 0, limit: 25, truncated: false, entities });
const offeringRef = (name: string, services: number, targets: number) => (
  { kind: 'offering', key: name, label: name, offering: name, services, targets, href: `/fleet/offerings/${name}` });

function mountView(props: Record<string, unknown> = {}) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const component = mount(FleetOfferingsView, { target, props: { refreshTick: 0, ...props } });
  return { target, done: () => { unmount(component); document.body.removeChild(target); } };
}

beforeEach(() => { entitiesFn.mockReset(); location.hash = ''; });

describe('FleetOfferingsView', () => {
  it('lists offerings in a table with their owners, lifecycle, availability, consumers, failed requests and observed targets', async () => {
    entitiesFn.mockResolvedValue(listResp([
      { ...offeringRef('postgresql', 2, 3), owner: '2 owners claim it', lifecycle: 'deprecated', availability: 'unavailable', availabilityProvenance: 'inferred', consumers: 4, failedRequests: 1 },
      { ...offeringRef('shared-config', 1, 0), owner: 'team:platform', lifecycle: 'supported', availability: 'unknown', availabilityProvenance: 'unknown', consumers: 2, hiddenConsumers: 2, hiddenProviders: 1, targetsUnknown: true },
    ]));
    const { target, done } = mountView({ text: 'sql' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="offering-list"] tbody tr').length).toBe(2));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['offering'], text: 'sql', limit: 25, sort: 'failed' }));
    expect(target.querySelector('h1')?.textContent).toBe('Platform offerings');
    expect(target.textContent).toContain('Services that platform teams publish for other teams to use, grouped by the service.offering their contracts declare.');
    expect(target.textContent).not.toContain('operational target');
    expect(Array.from(target.querySelectorAll('[data-testid="offering-list"] thead th')).map((th) => th.textContent?.trim()))
      .toEqual(['Offering', 'Owners', 'Lifecycle', 'Availability', 'Consumers', 'Failed ▼', 'Observed targets']);
    const [pg, sc] = Array.from(target.querySelectorAll('[data-testid="offering-list"] tbody tr'));
    const cell = (row: Element, label: string) => row.querySelector(`[data-label="${label}"]`)!;
    expect(pg.textContent).toContain('2 providers');
    expect(cell(pg, 'Owners').textContent).toContain('2 owners claim it');
    expect(cell(pg, 'Lifecycle').textContent?.trim()).toBe('deprecated');
    // The provenance is visible text on the badge, never only a title.
    expect(cell(pg, 'Availability').textContent?.trim()).toBe('unavailable · inferred');
    expect(cell(pg, 'Consumers').querySelector('a')?.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&consumes=postgresql');
    expect(cell(pg, 'Failed').querySelector('a')?.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&consumes=postgresql&phase=failed');
    expect(cell(pg, 'Observed targets').textContent?.trim()).toBe('3');
    // A withheld target count reads unknown, never 0; a restricted row never prints a bare 0.
    expect(cell(sc, 'Observed targets').textContent).toContain('unknown');
    expect(cell(sc, 'Observed targets').textContent).not.toMatch(/\b0\b/);
    expect(cell(sc, 'Availability').textContent?.trim()).toBe('unknown');
    // The hatch is a swatch beside the word, never the background behind it.
    expect(cell(sc, 'Availability').querySelector('.hatch')?.textContent).toBe('');
    expect(cell(sc, 'Availability').querySelector('.badge.hatch')).toBeNull();
    // What a restricted row leaves out is visible words, never a title alone (touch has no hover).
    expect(cell(sc, 'Consumers').textContent).toContain('+2 you may not see');
    expect(cell(sc, 'Consumers').querySelector('[title]')).toBeNull();
    expect(cell(sc, 'Failed').textContent).toContain('0 seen');
    expect(cell(sc, 'Failed').textContent).toContain('of the consumers you may see');
    expect(sc.querySelector('[data-testid="offering-hidden-providers"]')?.textContent).toBe('+1 provider you may not see');
    expect(pg.querySelector('[data-testid="offering-hidden-providers"]')).toBeNull();
    expect(Array.from(target.querySelectorAll('[data-testid="offering-list"] a.entity-link')).map((a) => a.getAttribute('href')))
      .toEqual(['#/fleet/offerings/postgresql', '#/fleet/offerings/shared-config']);
    done();
  });

  it('sorts by failed requests by default and offers Consumers and Failed as sortable headers', async () => {
    entitiesFn.mockResolvedValue(listResp([offeringRef('postgresql', 1, 3)]));
    const { target, done } = mountView({ sort: 'consumers' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ sort: 'consumers' }));
    const ths = Array.from(target.querySelectorAll('[data-testid="offering-list"] thead th[aria-sort]'));
    expect(ths.map((th) => `${th.textContent?.trim()}:${th.getAttribute('aria-sort')}`)).toEqual(['Consumers ▼:descending', 'Failed:none']);
    expect(ths[1].querySelector('a')?.getAttribute('href')).toBe('#/fleet/offerings');
    expect(ths[0].querySelector('a')?.getAttribute('href')).toBe('#/fleet/offerings?sort=consumers');
    done();
  });

  it('narrows to offerings with a failed request and by lifecycle, in the URL, the request and the chips', async () => {
    entitiesFn.mockResolvedValue(listResp([offeringRef('postgresql', 1, 3)]));
    const { target, done } = mountView({ lifecycle: 'sunset', failed: '1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ lifecycle: 'sunset', failed: true }));
    expect(target.querySelector('.filter-chips')?.textContent).toContain('Past sunset');
    expect(target.querySelector('.filter-chips')?.textContent).toContain('a failed request');
    const box = target.querySelector('[data-testid="offering-failed-filter"]') as HTMLInputElement;
    expect(box.checked).toBe(true);
    box.checked = false;
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet/offerings?lifecycle=sunset');
    done();
  });

  it('writes failed=1 to the URL when the failed-request box is checked', async () => {
    entitiesFn.mockResolvedValue(listResp([offeringRef('postgresql', 1, 3)]));
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    const box = target.querySelector('[data-testid="offering-failed-filter"]') as HTMLInputElement;
    box.checked = true;
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet/offerings?failed=1');
    done();
  });

  it('draws where the requests of every matched offering stand, with the Failed station listing the failed offerings', async () => {
    const aggregate = {
      offeringCount: 2, offeringPhases: { ready: 3, failed: 2, unknown: 1 }, offeringPhaseConsumers: { ready: 2, failed: 2, unknown: 1 },
      failedByOffering: [{ type: 'postgresql', services: 2 }],
    };
    entitiesFn.mockResolvedValue({ ...listResp([offeringRef('postgresql', 1, 3), offeringRef('redis', 1, 1)]), aggregate });
    const { target, done } = mountView({ text: 'sql' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offerings-figure"]')).not.toBeNull(), { timeout: 5000 });
    const fig = target.querySelector('[data-testid="offerings-figure"]')!;
    expect(fig.textContent).toContain('Are the requests for platform offerings ready?');
    expect(fig.textContent).toContain('Of 6 requests across 2 offerings, 3 are ready');
    const failedLink = fig.querySelector('a[data-lists]')!;
    expect(failedLink.getAttribute('data-lists')).toBe('1');
    expect(failedLink.getAttribute('href')).toBe('#/fleet/offerings?text=sql&failed=1');
    expect(fig.querySelector('a.chip')?.getAttribute('href')).toBe('#/fleet/offerings/postgresql');
    done();
  });

  it('explains how to declare an offering when none is declared', async () => {
    entitiesFn.mockResolvedValue(listResp([]));
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.textContent).toContain('No contract declares a platform offering yet.'));
    expect(target.textContent).toContain('Set service.offering in a contract (pactoVersion 2.4) to list it here.');
    done();
  });

  it('does not claim none is declared when knowledge is incomplete', async () => {
    entitiesFn.mockResolvedValue(listResp([], { ...meta, completeness: 'partial' }));
    const { target, done } = mountView();
    await vi.waitFor(() => expect(entitiesFn).toHaveBeenCalled());
    await new Promise((r) => setTimeout(r, 20));
    expect(target.textContent).not.toContain('No contract declares a platform offering yet.');
    done();
  });

  const inferredRef = (slug: string) => ({
    kind: 'service', key: `ghcr.io/acme/pacto-inferred/crossplane-6f1c/services/${slug}`, label: slug, declaration: 'inferred',
    href: `/fleet/services/ghcr.io%2Facme%2Fpacto-inferred%2Fcrossplane-6f1c%2Fservices%2F${slug}`,
    inferredOffering: {
      producer: 'crossplane-6f1c', offering: slug, from: `CompositeResourceDefinition x${slug}s.storage.acme.io`, generation: 2,
      classes: ['small', 'large'], asOf: '2026-11-23T10:02:00Z',
    },
  });

  it('keeps the inferred switch off by default and points at the inferred offerings beside the declared count', async () => {
    entitiesFn.mockResolvedValue({ ...listResp([offeringRef('postgresql', 1, 3)]), inferredTotal: 2 });
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    expect(entitiesFn).toHaveBeenCalledWith(expect.not.objectContaining({ declaration: 'inferred' }));
    const box = target.querySelector('[data-testid="offering-inferred-filter"]') as HTMLInputElement;
    expect(box.checked).toBe(false);
    // The header count stays declared-only; the inferred ones are a note beside it.
    expect(target.querySelector('h1')?.parentElement?.parentElement?.textContent).toContain('1 offering');
    const note = target.querySelector('[data-testid="offering-inferred-total"]') as HTMLAnchorElement;
    expect(note.textContent?.trim()).toBe('+2 inferred');
    expect(note.classList.contains('t-meta')).toBe(true);
    expect(note.getAttribute('href')).toBe('#/fleet/offerings?inferred=1');
    box.checked = true;
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet/offerings?inferred=1');
    done();
  });

  it('switches the same list to the inferred offerings, muted, with one mark and the accept hint in place of the numbers', async () => {
    entitiesFn.mockResolvedValue(listResp([inferredRef('xbucket')]));
    const { target, done } = mountView({ inferred: '1' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="offering-list"] tbody tr').length).toBe(1));
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['offering'], declaration: 'inferred' }));
    expect((target.querySelector('[data-testid="offering-inferred-filter"]') as HTMLInputElement).checked).toBe(true);
    expect(target.querySelector('.filter-chips')?.textContent).toContain('Shows:');
    expect(target.querySelector('.filter-chips')?.textContent).toContain('inferred');
    const row = target.querySelector('[data-testid="offering-list"] tbody tr') as HTMLElement;
    expect(row.classList.contains('ot-inferred')).toBe(true);
    expect(row.getAttribute('style') ?? '').not.toMatch(/opacity|filter/);
    expect(row.querySelectorAll('[data-testid="offering-inferred"]').length).toBe(1);
    (row.querySelector('[data-testid="offering-inferred"] .help-btn') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(row.querySelector('[data-testid="offering-inferred"] .prov-tip')).not.toBeNull());
    const tip = row.querySelector('[data-testid="offering-inferred"] .prov-tip')!.textContent ?? '';
    for (const w of ['crossplane-6f1c', 'CompositeResourceDefinition xxbuckets.storage.acme.io generation 2', 'small, large', `as of ${formatDateTime('2026-11-23T10:02:00Z')}`]) expect(tip).toContain(w);
    expect(tip).not.toContain('2026-11-23T10:02:00Z');
    // One cell replaces lifecycle, availability, consumers, failed and observed targets.
    const cells = row.querySelectorAll('td');
    expect(cells.length).toBe(1);
    expect(cells[0].getAttribute('colspan')).toBe('6');
    expect(cells[0].textContent).toContain('Inferred from CompositeResourceDefinition xxbuckets.storage.acme.io, classes small, large; accept to make it consumable');
    // Primary click opens the contributed service page.
    expect(row.querySelector('a.entity-link')?.getAttribute('href')).toBe('#/fleet/services/ghcr.io%2Facme%2Fpacto-inferred%2Fcrossplane-6f1c%2Fservices%2Fxbucket');
    expect(row.querySelector('bdi')).not.toBeNull();
    const box = target.querySelector('[data-testid="offering-inferred-filter"]') as HTMLInputElement;
    box.checked = false;
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet/offerings');
    done();
  });

  it('names the declared offering an accepted inferred one became, instead of the accept hint', async () => {
    const accepted = inferredRef('objectstore');
    (accepted.inferredOffering as Record<string, unknown>).acceptedAs = { kind: 'offering', key: 'objectstore', label: 'objectstore', href: '/fleet/offerings/objectstore' };
    entitiesFn.mockResolvedValue(listResp([accepted]));
    const { target, done } = mountView({ inferred: '1' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="offering-list"] tbody tr').length).toBe(1));
    const cell = target.querySelector('[data-testid="offering-list"] tbody td') as HTMLElement;
    expect(cell.textContent?.replace(/\s+/g, ' ')).toContain('accepted as objectstore');
    expect(cell.textContent).not.toContain('accept to make it consumable');
    expect(cell.querySelector('[data-testid="offering-inferred-accepted"] a.entity-link')).not.toBeNull();
    done();
  });

  it('drops the failed and lifecycle filters on the way to the inferred list, which no inferred row can match', async () => {
    entitiesFn.mockResolvedValue({ ...listResp([offeringRef('postgresql', 1, 3)]), inferredTotal: 2 });
    const { target, done } = mountView({ failed: '1', lifecycle: 'deprecated', text: 'redis' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-inferred-total"]')).not.toBeNull());
    const want = '#/fleet/offerings?text=redis&inferred=1';
    expect(target.querySelector('[data-testid="offering-inferred-total"]')?.getAttribute('href')).toBe(want);
    const box = target.querySelector('[data-testid="offering-inferred-filter"]') as HTMLInputElement;
    box.checked = true;
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe(want);
    done();
  });

  it('hides the failed and lifecycle filters while the inferred list shows', async () => {
    entitiesFn.mockResolvedValue(listResp([inferredRef('xbucket')]));
    const { target, done } = mountView({ inferred: '1' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="offering-list"] tbody tr').length).toBe(1));
    expect(target.querySelector('[data-testid="offering-failed-filter"]')).toBeNull();
    expect(target.querySelector('.ov-filters')?.textContent).not.toContain('Lifecycle');
    done();
  });

  it('keeps the none-declared state with 0 declared offerings and links the inferred ones', async () => {
    entitiesFn.mockResolvedValue({ ...listResp([]), inferredTotal: 3 });
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.textContent).toContain('No contract declares a platform offering yet.'));
    expect(target.querySelector('.ov-empty [data-testid="offering-inferred-total"]')?.getAttribute('href')).toBe('#/fleet/offerings?inferred=1');
    done();
  });

  it('shows the limitation notice on a partial inferred answer', async () => {
    entitiesFn.mockResolvedValue(listResp([inferredRef('xbucket')], { ...meta, completeness: 'partial', limitations: [{ code: 'SourceUnavailable', message: 'detection unread' }] }));
    const { target, done } = mountView({ inferred: '1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    expect(target.querySelector('.knowledge')).not.toBeNull();
    done();
  });

  const consumableRef = (name: string, providers: Record<string, unknown>[], total = providers.length) => ({
    ...offeringRef(name, total, 0), consumable: { providers, providersTotal: total, providersTruncated: total > providers.length },
  });
  const provider = (version: string, classes: string[], params: [string, string][], publisher = 'https://github.com/acme/pg/.github/workflows/publish.yml@refs/heads/main') => ({
    service: { kind: 'service', key: 'ghcr.io%2Facme/pg', label: 'pg' }, version, classes, publisher, acceptance: 'publisher', digest: 'sha256:4c1e5a', lifecycle: 'supported',
    parameters: params.map(([path, tier]) => ({ configuration: 'provisioning', path, tier, required: true, sensitive: false })),
    parametersTotal: params.length, parametersTruncated: false, guarantees: [], schemaPaths: [],
  });

  it('consumable filter sets the query and chip', async () => {
    entitiesFn.mockResolvedValue(listResp([offeringRef('postgresql', 1, 3)]));
    const { target, done } = mountView({ consumable: '1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['offering'], consumable: true }));
    expect(entitiesFn).toHaveBeenCalledWith(expect.not.objectContaining({ declaration: 'inferred' }));
    expect((target.querySelector('[data-testid="offering-consumable-filter"]') as HTMLInputElement).checked).toBe(true);
    expect(target.querySelector('.filter-chips')?.textContent).toContain('Consumable');
    expect(target.querySelector('.filter-chips')?.textContent).toContain('yes');
    done();
  });

  it('writes consumable=1 to the URL when the consumable box is checked', async () => {
    entitiesFn.mockResolvedValue(listResp([offeringRef('postgresql', 1, 3)]));
    const { target, done } = mountView({ failed: '1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    expect(entitiesFn).toHaveBeenCalledWith(expect.not.objectContaining({ consumable: true }));
    const box = target.querySelector('[data-testid="offering-consumable-filter"]') as HTMLInputElement;
    expect(box.checked).toBe(false);
    expect(box.parentElement?.textContent?.trim()).toBe('Only offerings you may consume');
    box.checked = true;
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet/offerings?failed=1&consumable=1');
    done();
  });

  it('consumable and inferred filters are exclusive', async () => {
    entitiesFn.mockResolvedValue(listResp([offeringRef('postgresql', 1, 3)]));
    const a = mountView({ inferred: '1', text: 'pg' });
    await vi.waitFor(() => expect(a.target.querySelector('[data-testid="offering-consumable-filter"]')).not.toBeNull());
    const box = a.target.querySelector('[data-testid="offering-consumable-filter"]') as HTMLInputElement;
    box.checked = true;
    box.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet/offerings?text=pg&consumable=1');
    a.done();
    const b = mountView({ consumable: '1', text: 'pg' });
    await vi.waitFor(() => expect(b.target.querySelector('[data-testid="offering-inferred-filter"]')).not.toBeNull());
    const inf = b.target.querySelector('[data-testid="offering-inferred-filter"]') as HTMLInputElement;
    inf.checked = true;
    inf.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet/offerings?text=pg&inferred=1');
    b.done();
  });

  it('consumable row shows version classes and tunable names', async () => {
    entitiesFn.mockResolvedValue(listResp([
      consumableRef('postgresql', [provider('17.0.0', ['small', 'large'], [['engine', 'contract'], ['class', 'contract'], ['storageGB', 'tunable'], ['backupRetentionDays', 'tunable']])], 3),
      offeringRef('redis', 1, 0),
    ]));
    const { target, done } = mountView({ consumable: '1' });
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="offering-list"] tbody tr').length).toBe(2));
    const [pg, rd] = Array.from(target.querySelectorAll('[data-testid="offering-list"] tbody tr'));
    const line = pg.querySelector('[data-testid="offering-consumable"]') as HTMLElement;
    expect(line.classList.contains('t-meta')).toBe(true);
    expect(line.textContent?.trim()).toBe('pg 17.0.0 · classes small, large · tunable storageGB, backupRetentionDays · +2 more providers');
    // The count says how many of the providers you may consume, never the total alone.
    expect(pg.querySelector('[data-testid="offering-providers"]')?.textContent).toBe('3 of 3 providers you may consume');
    const title = line.getAttribute('title') ?? '';
    expect(title).toContain('publisher https://github.com/acme/pg/.github/workflows/publish.yml@refs/heads/main');
    expect(title).toContain(`as of ${formatDateTime(meta.asOf)}`);
    expect(rd.querySelector('[data-testid="offering-consumable"]')).toBeNull();
    // No new column: the line lives in the Offering cell.
    expect(target.querySelectorAll('[data-testid="offering-list"] thead th').length).toBe(7);
    done();
  });

  it('consumable line names a sensitive or optional tunable field by path and never shows a value', async () => {
    const p = provider('1.0.0', [], [['storageGB', 'tunable']]);
    (p.parameters as Record<string, unknown>[]).push(
      { configuration: 'provisioning', path: 'adminPassword', tier: 'tunable', required: false, sensitive: true, default: 'hunter2' },
      { configuration: 'provisioning', path: 'replicas', tier: 'tunable', required: false, sensitive: false, default: 3 },
    );
    entitiesFn.mockResolvedValue(listResp([consumableRef('postgresql', [p])]));
    const { target, done } = mountView({ consumable: '1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-consumable"]')).not.toBeNull());
    const line = target.querySelector('[data-testid="offering-consumable"]') as HTMLElement;
    expect(line.textContent?.trim()).toBe('pg 1.0.0 · tunable storageGB, adminPassword, replicas');
    expect(line.getAttribute('title')).not.toContain('hunter2');
    done();
  });

  it('long consumable line is clipped with a title', async () => {
    const long = 'v'.repeat(200);
    entitiesFn.mockResolvedValue(listResp([consumableRef('postgresql', [provider(long, ['c'.repeat(80)], [['t'.repeat(90), 'tunable']])])]));
    const { target, done } = mountView({ consumable: '1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-consumable"]')).not.toBeNull());
    const line = target.querySelector('[data-testid="offering-consumable"]') as HTMLElement;
    expect(line.classList.contains('cell-clip')).toBe(true);
    expect(line.getAttribute('title')).toContain(line.textContent!.trim());
    expect(line.getAttribute('title')).toContain(long);
    done();
  });

  it('consumable line says a cut parameter or class list is cut and counts only consumable providers', async () => {
    const p = { ...provider('1.0.0', ['small', 'large'], [['size', 'tunable']]), parametersTotal: 60, parametersTruncated: true, classesTotal: 52, classesTruncated: true };
    entitiesFn.mockResolvedValue(listResp([{ ...consumableRef('postgresql', [p]), services: 2 }]));
    const { target, done } = mountView({ consumable: '1' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-consumable"]')).not.toBeNull());
    const line = target.querySelector('[data-testid="offering-consumable"]') as HTMLElement;
    expect(line.textContent?.trim()).toBe('pg 1.0.0 · classes small, large +50 more · tunable size · +59 more fields');
    expect(target.querySelector('[data-testid="offering-providers"]')?.textContent).toBe('1 of 2 providers you may consume');
    done();
  });

  it('a complete consumable answer names the providers it left out', async () => {
    const msg = 'Not consumable, not accepted: 1 provider of an offering you may see (redis); fix';
    entitiesFn.mockResolvedValue(listResp([], { ...meta, limitations: [{ code: 'OfferingNotAccepted', message: msg }] }));
    const { target, done } = mountView({ consumable: '1' });
    await vi.waitFor(() => expect(target.textContent).toContain('No matching offerings you may consume'));
    const left = target.querySelector('[data-testid="offering-consumable-left-out"]') as HTMLElement;
    expect(left.textContent).toBe(msg);
    expect(left.getAttribute('title')).toBe(msg);
    done();
  });

  it('empty partial consumable answer shows the copy and the knowledge banner', async () => {
    entitiesFn.mockResolvedValue(listResp([], { ...meta, completeness: 'partial', limitations: [{ code: 'OFFERING_ACCEPTANCE_UNKNOWN', message: 'read the offerings from a registry source that checks signatures' }] }));
    const { target, done } = mountView({ consumable: '1' });
    await vi.waitFor(() => expect(target.textContent).toContain('No matching offerings you may consume'));
    expect(target.querySelector('.knowledge')).not.toBeNull();
    expect(target.textContent).not.toContain('No contract declares a platform offering yet.');
    done();
  });

  it('removing the consumable chip clears it from the URL', async () => {
    entitiesFn.mockResolvedValue(listResp([offeringRef('postgresql', 1, 3)]));
    const { target, done } = mountView({ consumable: '1', text: 'pg' });
    await vi.waitFor(() => expect(target.querySelector('.filter-chips')).not.toBeNull());
    const chip = Array.from(target.querySelectorAll('.filter-chips button')).find((b) => (b.getAttribute('aria-label') ?? b.textContent ?? '').includes('Consumable')) as HTMLButtonElement;
    chip.click();
    expect(location.hash).toBe('#/fleet/offerings?text=pg');
    done();
  });

  it('publisher mark tip is reachable by focus', async () => {
    const long = 'a-very-long-publisher-identity@platform-team.example.com';
    entitiesFn.mockResolvedValue(listResp([
      { ...offeringRef('postgresql', 4, 1), publishers: ['acme', 'key:ab12ab12ab12', long], publishersMore: 2, signature: 'unverified' },
      { ...offeringRef('queue', 1, 1), publishers: ['acme'], signature: 'verified' },
      offeringRef('cache', 1, 1),
    ]));
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.querySelectorAll('[data-testid="offering-list"] tbody tr').length).toBe(3));
    const [pg, q, cache] = Array.from(target.querySelectorAll('[data-testid="offering-list"] tbody tr'));
    // One muted line inside the row header, under the name; long labels clip with a title.
    const line = pg.querySelector('th [data-testid="offering-publisher"]') as HTMLElement;
    expect(line.textContent).toContain(`acme, key:ab12ab12ab12, ${long} +2 more`);
    expect(line.querySelector('[title]')?.getAttribute('title')).toBe(`acme, key:ab12ab12ab12, ${long} +2 more`);
    expect(line.querySelector('bdi')).not.toBeNull();
    expect(line.classList.contains('ot-pub-verified')).toBe(false);
    expect(q.querySelector('[data-testid="offering-publisher"]')!.classList.contains('ot-pub-verified')).toBe(true);
    expect(cache.querySelector('[data-testid="offering-publisher"]')).toBeNull();
    const btn = line.querySelector('.help-btn') as HTMLButtonElement;
    expect(btn.getAttribute('aria-label')).toContain('Publisher');
    btn.focus(); flushSync();
    const tip = line.querySelector('.prov-tip') as HTMLElement;
    expect(tip.hidden).toBe(false);
    expect(tip.textContent).toContain('Signed by acme');
    expect(tip.textContent).toContain('Signature unverified');
    expect(tip.textContent).toContain('The consumable list says whether you may use it.');
    done();
  });

  it('offerings table keeps seven columns and colspan 6', async () => {
    entitiesFn.mockResolvedValue(listResp([{ ...offeringRef('postgresql', 1, 1), publishers: ['acme'], signature: 'verified' }]));
    const { target, done } = mountView();
    await vi.waitFor(() => expect(target.querySelector('[data-testid="offering-list"]')).not.toBeNull());
    expect(target.querySelectorAll('[data-testid="offering-list"] colgroup col').length).toBe(7);
    expect(target.querySelectorAll('[data-testid="offering-list"] thead th').length).toBe(7);
    expect(target.querySelectorAll('[data-testid="offering-list"] tbody tr > *').length).toBe(7);
    done();
    entitiesFn.mockResolvedValue(listResp([inferredRef('xbucket')]));
    const inf = mountView({ inferred: '1' });
    await vi.waitFor(() => expect(inf.target.querySelectorAll('[data-testid="offering-list"] tbody td').length).toBe(1));
    expect(inf.target.querySelector('[data-testid="offering-list"] tbody td')?.getAttribute('colspan')).toBe('6');
    expect(inf.target.querySelectorAll('[data-testid="offering-list"] colgroup col').length).toBe(7);
    inf.done();
  });
});
