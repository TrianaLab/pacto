import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { fullDetailFixture } from '../testkit.svelte.ts';

/**
 * Field homes (pkg/dashboard/field-homes.yaml, #600): every contract field and detail
 * payload attribute has a home page and section. pkg/dashboard/field_homes_test.go
 * keeps the record total; this test keeps the pages honest. Each page in
 * ENFORCED_PAGES is rendered with a fixture that carries every field and must render
 * one element with data-field="<id>" for every home on it: the id is the schema path
 * for a contract field and "<payload>:<path>" for a payload attribute. A page phase
 * adds its page once it renders all its homes; the final gate requires every page.
 *
 * One element may render several fields: data-field holds their ids separated by
 * spaces. A reference rendered as a link (an EntityLink) carries
 * data-field-ref="<payload>:<path>": its attributes are the linked entity's, whose own
 * page renders them, so the link is their home here. A page phase that enforces only
 * some sections of a page lists them; the page's last phase drops the list. Every
 * page is enforced whole since #600 P35 (allPagesEnforced).
 */

type Home = { today?: string; container?: string; home?: { page: string; section: string } };
const doc = load(readFileSync(join(process.cwd(), '..', 'field-homes.yaml'), 'utf8')) as {
  schema: Record<string, Home>;
  api: Record<string, Record<string, Home>>;
};

/** A page renderer mounts the page into target with full fixtures and resolves once
 *  it has rendered. */
export type PageRenderer = (target: HTMLElement) => Promise<void>;

/** The pages whose homes are enforced, keyed by the page name field-homes.yaml uses. */
export const ENFORCED_PAGES: Record<string, { render: PageRenderer; sections?: string[] }> = {
  service: { render: renderService },
  revision: { render: renderRevision },
  target: { render: renderTarget },
  stage: { render: renderStage },
  cluster: { render: renderCluster },
  owner: { render: renderOwner },
  domain: { render: renderDomain },
  person: { render: renderPerson },
  external: { render: renderExternal },
  // The decision page renders the change's signed record (RecordPanel, #600 P29).
  decision: { render: renderDecision },
  source: { render: renderSource },
  runs: { render: renderRuns },
  published: { render: renderPublished },
  'golden-path': { render: renderGoldenPath },
  offering: { render: renderOffering },
  'my-work': { render: renderMyWork },
};

const { detailFn, attentionFn, served } = vi.hoisted(() => ({ detailFn: vi.fn(), attentionFn: vi.fn(), served: {} as Record<string, () => Promise<unknown>> }));
vi.mock('./api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./api.ts')>();
  const none = () => Promise.reject(new Error('not served in this test'));
  return { ...actual, api: new Proxy({}, { get: (_, k) => (k === 'fleetEntityDetail' ? detailFn : k === 'fleetAttention' ? attentionFn : served[k as string] ?? none) }) };
});

/** renderService mounts the service page over full fixtures in its three variants: a
 *  declared service, a contributed one (its producer chain) and an inferred one (its
 *  observed workload). Together they render every home on the service page. */
async function renderService(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  attentionFn.mockResolvedValue({ items: [await fullDetailFixture('ProductAttentionItem')], total: 1, meta: { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' } });
  for (const variant of ['declared', 'contributed', 'inferred']) {
    const service = await fullDetailFixture('ProductServiceDetail');
    if (variant !== 'contributed') delete service.contribution;
    const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'service', declaration: variant === 'inferred' ? 'inferred' : 'declared' };
    detailFn.mockResolvedValue({ entity, service, entityStatus: await fullDetailFixture('Fleet.EntityStatus'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
    const host = target.appendChild(document.createElement('div'));
    mount(FleetEntityView, { target: host, props: { kind: 'service', entityKey: String(entity.key), refreshTick: 0 } });
    await vi.waitFor(() => expect(host.querySelector(variant === 'inferred' ? '.inferred-entity' : '.svc-entity')).toBeTruthy());
    flushSync();
  }
}

/** renderRevision mounts the contract page over full fixtures, as the current
 *  revision and as an older one (which names the current one). */
async function renderRevision(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  // DeliveryLifecycle reads on its own: a partial answer, so its listing note shows too.
  const lifecycle = await fullDetailFixture('LifecycleOutputBody');
  lifecycle.completeness = 'partial';
  served.deliveryLifecycle = async () => lifecycle;
  for (const current of [true, false]) {
    const revision = await fullDetailFixture('ProductRevisionDetail');
    revision.current = current;
    const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'revision' };
    detailFn.mockResolvedValue({ entity, revision, entityStatus: await fullDetailFixture('Fleet.EntityStatus'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
    const host = target.appendChild(document.createElement('div'));
    mount(FleetEntityView, { target: host, props: { kind: 'revision', entityKey: String(entity.key), refreshTick: 0, deliveryState: 'enabled' } });
    await vi.waitFor(() => expect(host.querySelector('.rev-entity')).toBeTruthy());
    await vi.waitFor(() => expect(host.querySelector('[data-testid="lifecycle-more"]')).toBeTruthy());
    flushSync();
  }
}

/** renderTarget mounts the target page over full fixtures. */
async function renderTarget(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  const t = await fullDetailFixture('ProductTargetDetail');
  t.linkState = 'exact';
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'target' };
  detailFn.mockResolvedValue({ entity, target: t, entityStatus: await fullDetailFixture('Fleet.EntityStatus'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
  const host = target.appendChild(document.createElement('div'));
  mount(FleetEntityView, { target: host, props: { kind: 'target', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('.tgt-entity')).toBeTruthy());
  flushSync();
}

/** renderStage mounts the Stage page over a full StageHistory. */
async function renderStage(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: StageView } = await import('../views/StageView.svelte');
  const h = await fullDetailFixture('StageHistory');
  // The undo offer names the change it undoes, by its operation.
  const op = String((h.entries as { operation: string }[])[0].operation);
  h.undoOffers = { [op]: { ...Object.values(h.undoOffers as object)[0], available: true } };
  served.deliveryHistory = async () => ({ histories: [h], asOf: h.asOf });
  const blame = await fullDetailFixture('BlameOutputBody');
  served.deliveryBlame = async () => blame;
  const undo = await fullDetailFixture('UndoOutputBody');
  undo.kind = 'rollback';
  served.deliveryUndo = async () => undo;
  // Who put the version here and how to undo the change open from the page, by their URL.
  location.hash = `#/delivery/stages/ns/stage?blame=1&undo=${encodeURIComponent(op)}`;
  const host = target.appendChild(document.createElement('div'));
  mount(StageView, { target: host, props: { namespace: String(h.namespace), name: 'stage' } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="stage-changes"]')).toBeTruthy());
  await vi.waitFor(() => expect(host.querySelector('[data-testid="blame-more"]')).toBeTruthy());
  await vi.waitFor(() => expect(host.querySelector('[data-testid="undo-more"]')).toBeTruthy());
  const fold = host.querySelector<HTMLDetailsElement>('[data-testid="undo-more"]')!;
  fold.open = true;
  fold.dispatchEvent(new Event('toggle'));
  await vi.waitFor(() => expect(host.querySelector('[data-testid="undo-more"] [data-testid="propose-panel"]')).toBeTruthy());
  flushSync();
}

/** renderOwner mounts the owner page over a full owner detail and team answer. */
async function renderOwner(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'owner' };
  detailFn.mockResolvedValue({ entity, owner: await fullDetailFixture('ProductOwnerDetail'), entityStatus: await fullDetailFixture('Fleet.EntityStatus'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
  const team = await fullDetailFixture('TeamAnswer');
  served.fleetTeam = async () => team;
  served.fleetEntities = async () => ({ entities: [], total: 0, meta: team.meta });
  const host = target.appendChild(document.createElement('div'));
  mount(FleetEntityView, { target: host, props: { kind: 'owner', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="team-card"]')).toBeTruthy());
  flushSync();
}

/** renderDomain mounts the domain page over a full domain detail. */
async function renderDomain(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'domain' };
  const meta = await fullDetailFixture('Fleet.ProductMeta');
  detailFn.mockResolvedValue({ entity, domain: await fullDetailFixture('ProductDomainDetail'), entityStatus: await fullDetailFixture('Fleet.EntityStatus'), meta, actions: [] });
  served.fleetEntities = async () => ({ entities: [], total: 0, meta });
  const host = target.appendChild(document.createElement('div'));
  mount(FleetEntityView, { target: host, props: { kind: 'domain', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="domain-relations"]')).toBeTruthy());
  flushSync();
}

/** renderExternal mounts the external system page over a full external answer. */
async function renderExternal(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'external' };
  detailFn.mockResolvedValue({ entity, external: await fullDetailFixture('Fleet.ExternalDetailData'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
  const host = target.appendChild(document.createElement('div'));
  mount(FleetEntityView, { target: host, props: { kind: 'external', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="external-facts"]')).toBeTruthy());
  flushSync();
}

/** renderPerson mounts the person page over a full person answer. */
async function renderPerson(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: PersonView } = await import('../views/PersonView.svelte');
  const p = await fullDetailFixture('PersonAnswer');
  served.fleetPerson = async () => p;
  const host = target.appendChild(document.createElement('div'));
  mount(PersonView, { target: host, props: { id: String(p.identity) } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="person-decisions"]')).toBeTruthy());
  flushSync();
}

/** renderDecision mounts the decision page over a full operation whose recorder wrote
 *  its record, and opens the signed record over a full record answer. */
async function renderDecision(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: DeliveryChangeView } = await import('../views/DeliveryChangeView.svelte');
  const op = await fullDetailFixture('OperationOutputBody');
  const rec = await fullDetailFixture('RecordOutputBody');
  served.deliveryOperation = async () => op;
  served.deliveryRecord = async () => rec;
  const host = target.appendChild(document.createElement('div'));
  mount(DeliveryChangeView, { target: host, props: { namespace: 'ns', name: 'op' } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="change-record"]')).toBeTruthy());
  const fold = host.querySelector<HTMLDetailsElement>('[data-testid="change-record"]')!;
  fold.open = true;
  fold.dispatchEvent(new Event('toggle'));
  await vi.waitFor(() => expect(host.querySelector('[data-testid="record-more"]')).toBeTruthy());
  flushSync();
}

/** renderCluster mounts the cluster page over a full cluster summary. */
async function renderCluster(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: ClusterView } = await import('../views/ClusterView.svelte');
  const c = await fullDetailFixture('Fleet.ClusterSummary');
  delete c.access;
  served.fleetEntities = async () => ({ entities: [], total: 0, meta: { clusters: [c], sources: [] } });
  served.fleetClusters = async () => null;
  const host = target.appendChild(document.createElement('div'));
  mount(ClusterView, { target: host, props: { name: String(c.id) } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="cluster-issuers"]')).toBeTruthy());
  flushSync();
}

/** renderSource mounts the data source page over a full source detail. */
async function renderSource(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  const src = await fullDetailFixture('ProductSourceDetail');
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'source' };
  detailFn.mockResolvedValue({ entity, source: src, meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
  const host = target.appendChild(document.createElement('div'));
  mount(FleetEntityView, { target: host, props: { kind: 'source', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('.source-entity')).toBeTruthy());
  flushSync();
}

/** renderGoldenPath mounts the service page of a golden path: a service whose contract
 *  declares service.template, over a full template detail. */
async function renderGoldenPath(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  attentionFn.mockResolvedValue({ items: [], total: 0, meta: { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' } });
  const service = await fullDetailFixture('ProductServiceDetail');
  service.template = await fullDetailFixture('ProductTemplateDetail');
  delete service.contribution;
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'service', declaration: 'declared', template: true };
  detailFn.mockResolvedValue({ entity, service, entityStatus: await fullDetailFixture('Fleet.EntityStatus'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
  const host = target.appendChild(document.createElement('div'));
  mount(FleetEntityView, { target: host, props: { kind: 'service', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="golden-path"]')).toBeTruthy());
  flushSync();
}

/** renderOffering mounts the offering page over a full offering detail. */
async function renderOffering(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: FleetEntityView } = await import('../views/FleetEntityView.svelte');
  const entity: Record<string, unknown> = { ...(await fullDetailFixture('ProductRef')), kind: 'offering' };
  detailFn.mockResolvedValue({ entity, offering: await fullDetailFixture('ProductOfferingDetail'), meta: await fullDetailFixture('Fleet.ProductMeta'), actions: [] });
  const host = target.appendChild(document.createElement('div'));
  mount(FleetEntityView, { target: host, props: { kind: 'offering', entityKey: String(entity.key), refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('.offering-entity')).toBeTruthy());
  flushSync();
}

/** renderMyWork mounts My work over one full attention item the reader must fix. */
async function renderMyWork(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: MyWorkView } = await import('../views/MyWorkView.svelte');
  const item = await fullDetailFixture('ProductAttentionItem');
  item.severity = 'error';
  attentionFn.mockResolvedValue({ items: [item], total: 1, severities: { errors: 1, warnings: 0, infos: 0, unknown: 0 }, meta: { asOf: '2026-11-25T10:00:00Z', completeness: 'complete' } });
  served.fleetFeed = async () => ({ events: [] });
  const host = target.appendChild(document.createElement('div'));
  mount(MyWorkView, { target: host, props: { params: {} } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="mywork-fix"]')).toBeTruthy());
  flushSync();
}

/** renderPublished mounts the Published page over a full trust answer: a partial one,
 *  so its listing note shows, with a signer waiting, so the fold opens. */
async function renderPublished(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: DeliveryPublishView } = await import('../views/DeliveryPublishView.svelte');
  const trust = await fullDetailFixture('TrustOutputBody');
  trust.completeness = 'partial';
  served.deliveryTrust = async () => trust;
  served.deliveryPublished = async () => ({ services: [], page: { total: 0, offset: 0, limit: 20 }, asOf: trust.asOf, completeness: 'complete' });
  served.deliveryRefusals = async () => ({ recorded: false, refusals: [] });
  const host = target.appendChild(document.createElement('div'));
  mount(DeliveryPublishView, { target: host, props: {} });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="trust-rule"]')).toBeTruthy());
  flushSync();
}

/** renderRuns mounts the run records page over a full records answer. */
async function renderRuns(target: HTMLElement): Promise<void> {
  // @ts-expect-error — Svelte component has no declaration file
  const { default: RunsView } = await import('../views/RunsView.svelte');
  const ans = await fullDetailFixture('StatsRecordsAnswer');
  served.statsRecords = async () => ans;
  const host = target.appendChild(document.createElement('div'));
  mount(RunsView, { target: host, props: { capabilities: { stats: true }, params: { metric: 'blocked' }, refreshTick: 0 } });
  await vi.waitFor(() => expect(host.querySelector('[data-testid="run-card"]')).toBeTruthy());
  flushSync();
}

/** rendered says whether the page renders the field id: its own data-field token, or
 *  the reference link of one of its ancestors' paths. */
function rendered(target: HTMLElement, id: string): boolean {
  if (target.querySelector(`[data-field~="${CSS.escape(id)}"]`)) return true;
  return Array.from(target.querySelectorAll('[data-field-ref]')).some((el) => id.startsWith(`${el.getAttribute('data-field-ref')}.`));
}

const homes = [
  ...Object.entries(doc.schema).map(([path, h]) => ({ id: path, h })),
  ...Object.entries(doc.api).flatMap(([payload, entries]) =>
    Object.entries(entries).map(([path, h]) => ({ id: `${payload}:${path}`, h }))),
].filter(({ h }) => h.home);

const pages = new Set(homes.map(({ h }) => h.home!.page));

/** valueAt reads a field-homes path ([] takes the first item, {} the first value). */
function valueAt(root: unknown, path: string): unknown {
  let cur: unknown = root;
  for (const part of path.split('.')) {
    const key = part.replace(/(\[\]|\{\})$/, '');
    cur = (cur as Record<string, unknown> | undefined)?.[key];
    if (part.endsWith('[]')) cur = (cur as unknown[] | undefined)?.[0];
    if (part.endsWith('{}')) cur = Object.values((cur as object | undefined) ?? {})[0];
  }
  return cur;
}

describe('field homes', () => {
  it('enforces only pages field-homes.yaml names', () => {
    for (const page of Object.keys(ENFORCED_PAGES)) expect(pages).toContain(page);
  });

  // allPagesEnforced (#600 P35): every page of field-homes.yaml is rendered whole, no
  // page and no section left out.
  it('allPagesEnforced', () => {
    expect(Object.keys(ENFORCED_PAGES).sort()).toEqual([...pages].sort());
    expect(Object.entries(ENFORCED_PAGES).filter(([, p]) => p.sections).map(([name]) => name)).toEqual([]);
  });

  it.each(Object.keys(doc.api))('fullDetailFixture carries every attribute of %s', async (payload) => {
    const fixture = await fullDetailFixture(payload);
    const missing = Object.entries(doc.api[payload])
      .filter(([path, h]) => h.home && valueAt(fixture, path) === undefined)
      .map(([path]) => path);
    expect(missing).toEqual([]);
  });

  describe.each(Object.entries(ENFORCED_PAGES))('page %s', (page, { render, sections }) => {
    let target: HTMLElement;
    afterEach(() => { target?.remove(); location.hash = ''; });

    it('renders a data-field element for every home on it', async () => {
      target = document.body.appendChild(document.createElement('div'));
      await render(target);
      const missing = homes
        .filter(({ h }) => h.home!.page === page && (!sections || sections.includes(h.home!.section)))
        .filter(({ id }) => !rendered(target, id))
        .map(({ id }) => id);
      expect(missing).toEqual([]);
    }, 30_000); // a page may mount several variants over full fixtures
  });
});
