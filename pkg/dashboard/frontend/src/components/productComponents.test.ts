/**
 * Render tests for the product components. These assert the behaviors that
 * matter for the product journey: entity links use canonical/backend hrefs (never
 * invented), empty states are honest about knowledge, source health is navigable and
 * least-healthy-first, and summary counts navigate to real filtered views.
 */
import { describe, it, expect, beforeEach, afterEach } from 'vitest';
import { mount, unmount } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import EntityLink from './EntityLink.svelte';
// @ts-expect-error
import EntityIdentity from './EntityIdentity.svelte';
// @ts-expect-error
import Breadcrumbs from './Breadcrumbs.svelte';
// @ts-expect-error
import NodeDrawer from './NodeDrawer.svelte';
// @ts-expect-error
import ProductEmptyState from './ProductEmptyState.svelte';
// @ts-expect-error
import SourceHealth from './SourceHealth.svelte';
// @ts-expect-error
import OperationalSummary from './OperationalSummary.svelte';
// @ts-expect-error
import PreviewSection from './PreviewSection.svelte';
// @ts-expect-error
import KnowledgeBanner from './KnowledgeBanner.svelte';
// @ts-expect-error
import RelationshipList from './RelationshipList.svelte';
// @ts-expect-error
import FindingList from './FindingList.svelte';
// @ts-expect-error
import PageHeader from './PageHeader.svelte';
// @ts-expect-error
import OwnershipFact from './OwnershipFact.svelte';
// @ts-expect-error
import SchemaContent from './SchemaContent.svelte';
// @ts-expect-error
import BundleProvenance from './BundleProvenance.svelte';
import { decideViewState, snapshotKnowledge } from '../lib/knowledgeState.ts';
import { inService } from '../lib/identityContext.ts';

let target: HTMLElement;
let comp: ReturnType<typeof mount> | null = null;
beforeEach(() => { target = document.createElement('div'); document.body.appendChild(target); });
afterEach(() => { if (comp) { unmount(comp); comp = null; } document.body.removeChild(target); });

describe('EntityLink', () => {
  it('adopts the authoritative backend href verbatim', () => {
    comp = mount(EntityLink, { target, props: { ref: { kind: 'target', key: 'prod/k8s/app', label: 'app', href: '/fleet/targets/prod%2Fk8s%2Fapp' } } });
    const a = target.querySelector('a.entity-link') as HTMLAnchorElement;
    expect(a.getAttribute('href')).toBe('#/fleet/targets/prod%2Fk8s%2Fapp');
  });

  it('falls back to the centralized (kind,key) builder when no href is present', () => {
    comp = mount(EntityLink, { target, props: { ref: { kind: 'service', key: 'domain-a/payments', label: 'payments' } } });
    const a = target.querySelector('a.entity-link') as HTMLAnchorElement;
    expect(a.getAttribute('href')).toBe('#/fleet/services/domain-a%2Fpayments');
  });
});

describe('EntityIdentity disambiguation', () => {
  it('shows domain so same-named services in different domains are distinguishable', () => {
    comp = mount(EntityIdentity, { target, props: { ref: { kind: 'service', key: 'domain-a/payments', label: 'payments', domain: 'domain-a' } } });
    expect(target.textContent).toContain('payments');
    expect(target.textContent).toContain('registry domain-a');
    expect(target.textContent).toContain('Service');
  });

  it('abbreviates a content digest instead of overflowing the row, keeping the exact value', () => {
    const digest = `sha256:${'a1b2c3d4'.repeat(8)}`;
    comp = mount(EntityIdentity, {
      target,
      props: { ref: { kind: 'revision', key: `svc@${digest}`, label: 'svc 1.0.0', secondary: digest } },
    });
    const bit = Array.from(target.querySelectorAll('.ei-context span')).at(-1) as HTMLElement;
    expect(bit.textContent).toBe('a1b2c3d4a1b2…');
    expect(bit.getAttribute('title')).toBe(digest); // precision preserved, not discarded
  });

  it('renders a data source status as health, matching its own detail page', () => {
    comp = mount(EntityIdentity, { target, props: { ref: { kind: 'source', key: 'edge-cluster', label: 'edge-cluster', status: 'unavailable' } } });
    const badge = target.querySelector('.tag') as HTMLElement;
    expect(badge.textContent).toBe('Unavailable');       // not the raw lowercase enum
    expect(badge.className).toContain('tone-err');       // not neutral grey
    expect(target.querySelector('.status-badge')).toBeNull();
  });

  // Every list row carried its context bits unconditionally, so the commonest rows in
  // the product read the same word twice in 40 pixels and wrapped onto a second line
  // for it: "payments-service 1.2.0 · payments-service" and
  // "prod/k8s/orders-service · orders-service · prod".
  it('drops a context bit the label already spells out', () => {
    comp = mount(EntityIdentity, {
      target,
      props: { ref: { kind: 'revision', key: 'payments-service@sha256:ab', label: 'payments-service 1.2.0', parentService: 'payments-service' } },
    });
    expect(target.querySelector('.ei-context')).toBeNull();
    unmount(comp); comp = null;
    comp = mount(EntityIdentity, {
      target,
      props: { ref: { kind: 'target', key: 'prod/k8s/orders-service', label: 'prod/k8s/orders-service', parentService: 'orders-service', scope: 'prod' } },
    });
    expect(target.querySelector('.ei-context')).toBeNull();
  });

  it('keeps a context bit the label only partly resembles', () => {
    // "orders" is not a whole segment of "prod/k8s/orders-service", and a target whose
    // own name differs from its service still has to say which service it belongs to.
    comp = mount(EntityIdentity, {
      target,
      props: { ref: { kind: 'target', key: 'prod/k8s/gw', label: 'prod/k8s/gw', parentService: 'api-gateway', scope: 'prod' } },
    });
    expect(target.querySelector('.ei-context')?.textContent).toContain('api-gateway');
  });

  it('leaves short human context alone (no tooltip, no ellipsis)', () => {
    comp = mount(EntityIdentity, { target, props: { ref: { kind: 'target', key: 'prod/k8s/app', label: 'app', scope: 'prod' } } });
    const bit = target.querySelector('.ei-context span') as HTMLElement;
    expect(bit.textContent).toBe('prod');
    expect(bit.getAttribute('title')).toBeNull();
  });
});

describe('ProductEmptyState — honest knowledge states', () => {
  it('an empty result under incomplete knowledge is NEVER an all-clear', () => {
    const partial = snapshotKnowledge({ sources: [{ status: 'partial' }] });
    const state = decideViewState({ loading: false, itemCount: 0, knowledge: partial });
    comp = mount(ProductEmptyState, { target, props: { state, noun: 'attention items' } });
    const text = target.textContent || '';
    expect(text).toContain('No attention items known');
    expect(text).toContain('Partial knowledge');
    expect(text).not.toMatch(/all clear/i);
    expect(text).not.toMatch(/everything is healthy/i);
  });

  it('a genuinely empty fleet (complete knowledge) reads as empty, not degraded', () => {
    const complete = snapshotKnowledge({ completeness: 'complete', sources: [{ status: 'available' }] });
    const state = decideViewState({ loading: false, itemCount: 0, knowledge: complete });
    comp = mount(ProductEmptyState, { target, props: { state, noun: 'services' } });
    expect(target.textContent).toContain('No services yet');
    expect(target.textContent).not.toContain('incomplete');
  });

  it('a filtered-empty result offers to clear filters', () => {
    let cleared = false;
    const state = decideViewState({ loading: false, itemCount: 0, filtered: true, knowledge: snapshotKnowledge(null) });
    comp = mount(ProductEmptyState, { target, props: { state, noun: 'results', onClearFilters: () => { cleared = true; } } });
    expect(target.textContent).toContain('No matching results');
    (target.querySelector('.ps-btn') as HTMLButtonElement).click();
    expect(cleared).toBe(true);
  });

  it('a backend error is distinct from empty and offers retry', () => {
    const state = decideViewState({ loading: false, itemCount: 0, error: new Error('down') });
    comp = mount(ProductEmptyState, { target, props: { state, onRetry: () => {} } });
    expect(target.textContent).toContain('Can’t reach the Pacto backend');
  });

  it('scenario 14: an unknown entity (404) renders a real not-found state', async () => {
    const { ApiError } = await import('../lib/api.ts');
    const state = decideViewState({ loading: false, itemCount: 0, error: new ApiError(404, 'no revision with this key') });
    comp = mount(ProductEmptyState, { target, props: { state, noun: 'revision' } });
    expect(state.kind).toBe('not-found');
    expect(target.textContent).toContain('Not found');
    expect(target.textContent).toContain('no revision with this key');
  });

  it('a bare "not found" from the backend is said once, with a way back', async () => {
    const { ApiError } = await import('../lib/api.ts');
    const state = decideViewState({ loading: false, itemCount: 0, error: new ApiError(404, 'not found') });
    comp = mount(ProductEmptyState, { target, props: { state } });
    expect(target.textContent?.match(/not found/gi)).toHaveLength(1);
    expect(target.querySelector('a')?.getAttribute('href')).toBe('#/fleet');
  });

  it('scenario 15: a schema/contract incompatibility renders an explicit error state', async () => {
    const { SchemaCompatibilityError } = await import('../lib/api.ts');
    const state = decideViewState({ loading: false, itemCount: 0, error: new SchemaCompatibilityError('pacto.dev/fleet-product/v2') });
    comp = mount(ProductEmptyState, { target, props: { state } });
    expect(state.kind).toBe('schema-error');
    expect(target.textContent).toContain('Dashboard is out of date');
  });
});

describe('SourceHealth', () => {
  it('lists least-healthy first and links each source to its detail', () => {
    comp = mount(SourceHealth, {
      target,
      props: { sources: [{ id: 'oci', status: 'available' }, { id: 'k8s', status: 'unavailable' }, { id: 'local', status: 'stale' }] },
    });
    const links = Array.from(target.querySelectorAll('a.sh-chip')) as HTMLAnchorElement[];
    expect(links[0].textContent).toContain('k8s');       // unavailable first
    expect(links[0].getAttribute('href')).toBe('#/fleet/sources/k8s');
    expect(links[1].textContent).toContain('local');     // then stale
    expect(links[2].textContent).toContain('oci');       // available last
  });

  it('folds forty healthy sources into one chip and keeps every unhealthy one', () => {
    const sources = [{ id: 'k8s', status: 'unavailable' }, ...Array.from({ length: 40 }, (_, i) => ({ id: `oci-${i}`, status: 'available' }))];
    comp = mount(SourceHealth, { target, props: { sources } });
    const links = Array.from(target.querySelectorAll('a.sh-chip')) as HTMLAnchorElement[];
    expect(links.map((a) => a.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['k8s Unavailable', '40 available']);
    expect(links[1].getAttribute('href')).toBe('#/fleet/sources?sourceHealth=available');
  });

  // The trust figure beside these chips leaves an advisory source that is not available
  // out, so it gets no warning chip; an available one is a healthy source like any other.
  it('gives an advisory source that is not available no chip', () => {
    comp = mount(SourceHealth, { target, props: { sources: [
      { id: 'mesh', status: 'partial', advisory: true }, { id: 'registry', status: 'partial' }, { id: 'hints', status: 'available', advisory: true },
    ] } });
    const links = Array.from(target.querySelectorAll('a.sh-chip')).map((a) => a.textContent?.replace(/\s+/g, ' ').trim());
    expect(links).toEqual(['registry Partial', 'hints Available']);
  });

  it('SourceHealth names a scoped source', () => {
    comp = mount(SourceHealth, { target, props: { sources: [{ id: 'k8s', kind: 'kubernetes', status: 'partial', namespaces: ['payments', 'ledger'] }] } });
    const chip = target.querySelector('a.sh-chip') as HTMLAnchorElement;
    expect(chip.textContent?.replace(/\s+/g, ' ')).toContain('Watches ledger and payments');
    expect(target.textContent).not.toContain('Could not read');
  });

  it('SourceHealth says every watched namespace is hidden from the reader', () => {
    comp = mount(SourceHealth, { target, props: { sources: [{ id: 'k8s', kind: 'kubernetes', status: 'partial', namespaces: [], namespacesTotal: 3 }] } });
    const scope = target.querySelector('.sh-scope') as HTMLElement;
    expect(scope.textContent).toBe('Watches 3 namespaces you may not read');
    expect(scope.getAttribute('title')).toBe('3 namespaces you may not read');
  });

  it('SourceHealth counts names it may not show', () => {
    comp = mount(SourceHealth, { target, props: { sources: [{ id: 'k8s', kind: 'kubernetes', status: 'partial', namespaces: ['payments'], namespacesTotal: 3 }] } });
    expect((target.querySelector('.sh-scope') as HTMLElement).textContent).toBe('Watches payments and 2 more');
  });

  it('SourceHealth names an unreadable namespace', () => {
    comp = mount(SourceHealth, {
      target,
      props: {
        sources: [{ id: 'k8s', kind: 'kubernetes', status: 'partial', namespaces: ['payments'] }],
        limitations: [
          { code: 'K8S_NAMESPACE_UNREADABLE', source: 'k8s', message: 'source k8s could not read namespace ledger: forbidden' },
          { code: 'K8S_NAMESPACE_UNREADABLE', source: 'other', message: 'source other could not read namespace billing: forbidden' },
        ],
      },
    });
    const chip = target.querySelector('a.sh-chip') as HTMLAnchorElement;
    const t = chip.textContent?.replace(/\s+/g, ' ') || '';
    expect(t).toContain('Watches payments');
    expect(t).toContain('Could not read ledger');
    expect(t).not.toContain('billing');
  });
});

describe('OperationalSummary', () => {
  const summaryProps = (over = {}) => ({
    summary: {
      servicesNeedingAttention: 2, services: 4, revisions: 9, targets: 7,
      exactTargetLinks: 5, inferredTargetLinks: 1, ambiguousTargetLinks: 1, unresolvedTargetLinks: 0,
      compliantTargets: 4, nonCompliantTargets: 2, unknownTargets: 1, invalidTargets: 0, otherComplianceTargets: 0,
      observedOnlyRelationships: 3, ...over,
    },
    entryPoints: [
      // The backend's first attention entry point is the UNCATEGORISED one: the same
      // "all attention" count the lead tile already shows.
      { label: 'Services needing attention', count: 2, view: 'attention', severity: 'warning', href: '/fleet/attention' },
      { label: 'Operational targets not compliant', count: 2, view: 'attention', category: 'non-compliant', severity: 'error', href: '/fleet/attention?category=non-compliant' },
      { label: 'Operational targets with stale evidence', count: 4, view: 'attention', category: 'stale', severity: 'warning', href: '/fleet/attention?category=stale' },
      { label: 'Undeclared runtime dependencies observed', count: 3, view: 'attention', category: 'undeclared', severity: 'info', href: '/fleet/attention?category=undeclared' },
      // Incomplete sources opens the sources list filtered to the incomplete ones.
      { label: 'Incomplete sources', count: 1, view: 'sources', category: 'incomplete', severity: 'warning', href: '/fleet/sources?sourceHealth=incomplete' },
    ],
    attentionTotal: 6,
  });

  // Every entry prints the backend's label verbatim, and only entry points that lead
  // somewhere else are rendered at all. The lead tile and the uncategorised entry point
  // are the same measurement (two wordings, one number).
  //
  // Eight identical tiles made the reader redo the ranking the backend had already done,
  // so the backend's own grade now decides the treatment: errors share the grid with the
  // lead tile, everything milder becomes one compact line.
  it('leads with the errors and compacts the milder grades in a few words, the backend wording as the title', () => {
    comp = mount(OperationalSummary, { target, props: summaryProps() });
    expect(Array.from(target.querySelectorAll('.tile-grid .tile-label')).map((n) => n.textContent)).toEqual([
      'Services need attention',
      'Operational targets not compliant',
    ]);
    // Demoting the treatment must not delete the number: the milder entries keep their
    // exact count and stay one click away.
    const sec = Array.from(target.querySelectorAll('.op-secondary a.op-sec'));
    expect(sec.map((n) => n.querySelector('.op-sec-label')?.textContent)).toEqual(['stale evidence', 'undeclared runtime calls', 'incomplete sources']);
    expect(sec.map((n) => n.querySelector('.op-sec-label')?.getAttribute('title'))).toEqual([
      'Operational targets with stale evidence',
      'Undeclared runtime dependencies observed',
      'Incomplete sources',
    ]);
    expect(sec.map((n) => n.querySelector('.op-sec-count')?.textContent)).toEqual(['4', '3', '1']);
    expect(sec[2].getAttribute('href')).toBe('#/fleet/sources?sourceHealth=incomplete');
  });

  it('shortens the unowned chip that counts services and external systems', () => {
    const p = summaryProps();
    p.entryPoints.push({ label: 'Services and external systems with no owner', count: 3, view: 'attention', category: 'unowned', severity: 'info', href: '/fleet/attention?category=unowned' });
    comp = mount(OperationalSummary, { target, props: p });
    const chip = Array.from(target.querySelectorAll('.op-secondary a.op-sec')).find((a) => a.textContent?.includes('unowned')) as HTMLElement;
    expect(chip.querySelector('.op-sec-label')?.textContent).toBe('unowned services and systems');
    expect(chip.querySelector('.op-sec-label')?.getAttribute('title')).toBe('Services and external systems with no owner');
    expect(chip.querySelector('.op-sec-count')?.textContent).toBe('3');
  });

  it('leads with failing health checks and keeps knowledge gaps a secondary chip', () => {
    const p = summaryProps();
    p.entryPoints.push(
      { label: 'Operational targets failing their health check', count: 2, view: 'attention', category: 'health', severity: 'warning', href: '/fleet/attention?category=health' },
      { label: 'Gaps in what the contracts say', count: 9, view: 'attention', category: 'knowledge', severity: 'info', href: '/fleet/attention?category=knowledge' },
    );
    comp = mount(OperationalSummary, { target, props: p });
    const health = Array.from(target.querySelectorAll('.tile-grid a.tile')).find((t) => t.textContent?.includes('health check')) as HTMLAnchorElement;
    expect(health.getAttribute('href')).toBe('#/fleet/attention?category=health');
    const chip = Array.from(target.querySelectorAll('.op-secondary a.op-sec')).find((a) => a.textContent?.includes('knowledge gaps')) as HTMLElement;
    expect(chip.querySelector('.op-sec-label')?.textContent).toBe('knowledge gaps');
    expect(chip.querySelector('.op-sec-label')?.getAttribute('title')).toBe('Gaps in what the contracts say');
    expect(target.querySelector('.op-secondary')?.textContent).not.toContain('health');
  });

  it('sends every entry to the backend href it arrived with', () => {
    comp = mount(OperationalSummary, { target, props: summaryProps() });
    const nonCompliant = Array.from(target.querySelectorAll('a.tile')).find((t) => t.textContent?.includes('not compliant')) as HTMLAnchorElement;
    expect(nonCompliant.getAttribute('href')).toBe('#/fleet/attention?category=non-compliant');
    const stale = Array.from(target.querySelectorAll('a.op-sec')).find((a) => a.textContent?.includes('stale evidence')) as HTMLAnchorElement;
    expect(stale.getAttribute('href')).toBe('#/fleet/attention?category=stale');
    // The lead tile links to the full attention list.
    const lead = target.querySelector('a.tile-lead') as HTMLAnchorElement;
    expect(lead.getAttribute('href')).toBe('#/fleet/attention');
  });

  // Every non-zero tile used to be amber, so the overview graded a confirmed drift and
  // an undeclared runtime call the same, and the attention list directly below it then
  // badged them Error and Info. Each entry now carries the backend's grade for the
  // category, which is the grade its own items carry.
  it('grades an entry the same way the items behind it are graded', () => {
    comp = mount(OperationalSummary, { target, props: summaryProps() });
    const toneOf = (text: string) => (Array.from(target.querySelectorAll('a.tile, a.op-sec'))
      .find((t) => t.textContent?.includes(text)) as HTMLElement).className;
    expect(toneOf('not compliant')).toContain('tone-err');
    expect(toneOf('stale evidence')).toContain('tone-warn');
    expect(toneOf('undeclared runtime calls')).toContain('tone-info');
    expect(toneOf('Services need attention')).toContain('tone-warn');
  });

  it('reads a clean count as clean whatever the category grade', () => {
    const props = summaryProps();
    props.entryPoints = props.entryPoints.map((ep) => ({ ...ep, count: 0 }));
    comp = mount(OperationalSummary, { target, props });
    const entry = Array.from(target.querySelectorAll('a.tile, a.op-sec')).find((t) => t.textContent?.includes('undeclared')) as HTMLElement;
    expect(entry.className).toContain('tone-ok');
  });

  // The subtitle counts the items the lead tile's services hold, read from the lead
  // entry point; an engine without itemCount falls back to the attention total.
  it('says how many items the lead tile services hold', () => {
    const props = summaryProps();
    props.entryPoints = props.entryPoints.map((ep) => (ep.category ? ep : { ...ep, itemCount: 1 }));
    comp = mount(OperationalSummary, { target, props });
    expect(target.querySelector('.tile-lead .tile-sub')?.textContent).toBe('1 attention item');
    unmount(comp); comp = null;
    comp = mount(OperationalSummary, { target, props: summaryProps() });
    expect(target.querySelector('.tile-lead .tile-sub')?.textContent).toBe('6 attention items');
  });

  // A grade a newer engine spells differently must not quietly become a footnote: only
  // the grades this build can read AS milder than an error are allowed to be compacted.
  it('promotes an entry point whose grade this build does not recognise', () => {
    const props = summaryProps();
    props.entryPoints = [...props.entryPoints, { label: 'Contracts revoked upstream', count: 1, view: 'services', severity: 'catastrophic', href: '/fleet/services' }];
    comp = mount(OperationalSummary, { target, props });
    expect(Array.from(target.querySelectorAll('.tile-grid .tile-label')).map((n) => n.textContent))
      .toContain('Contracts revoked upstream');
  });
});

describe('ProductEmptyState — filtered-empty never hides incompleteness', () => {
  it('a filter matching nothing UNDER incomplete knowledge shows BOTH facts', () => {
    const partial = snapshotKnowledge({ sources: [{ status: 'partial' }] });
    const state = decideViewState({ loading: false, itemCount: 0, filtered: true, knowledge: partial });
    comp = mount(ProductEmptyState, { target, props: { state, noun: 'services' } });
    const text = target.textContent || '';
    expect(text).toContain('No matching services');   // the filter matched nothing
    expect(text).toContain('Partial knowledge');       // AND knowledge is incomplete
  });

  it('a filter matching nothing under COMPLETE knowledge shows no incompleteness caveat', () => {
    const complete = snapshotKnowledge({ completeness: 'complete', sources: [{ status: 'available' }] });
    const state = decideViewState({ loading: false, itemCount: 0, filtered: true, knowledge: complete });
    comp = mount(ProductEmptyState, { target, props: { state, noun: 'services' } });
    const text = target.textContent || '';
    expect(text).toContain('No matching services');
    expect(text).not.toMatch(/knowledge/i);
    expect(text).not.toMatch(/incomplete/i);
  });
});

describe('PreviewSection — honest known vs unknown totals', () => {
  const count = (t: HTMLElement) => t.querySelector('[data-testid="preview-count"]')?.textContent?.trim() ?? '';
  const more = (t: HTMLElement) => t.querySelector('[data-testid="preview-more"]')?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

  it('known total keeps the count-of-total behavior', () => {
    comp = mount(PreviewSection, { target, props: { title: 'Findings', total: 37, count: 20, truncated: true } });
    expect(count(target)).toBe('20 of 37');
    expect(more(target)).toContain('Showing 20 of 37.');
  });

  it('known total, not truncated: count of total, no continuation line', () => {
    comp = mount(PreviewSection, { target, props: { title: 'Revisions', total: 5, count: 5, truncated: false } });
    expect(count(target)).toBe('5 of 5');
    expect(target.querySelector('[data-testid="preview-more"]')).toBeNull();
  });

  it('unknown total + truncated NEVER says X of X (service relationships case)', () => {
    // RelationshipsPreview from an already-truncated neighborhood: count=200, total absent.
    comp = mount(PreviewSection, { target, props: { title: 'Observed traffic and differences', total: null, count: 200, truncated: true } });
    const text = target.textContent || '';
    expect(text).not.toContain('200 of 200');
    expect(text).not.toMatch(/\bof\b/); // no synthesized "of <total>" anywhere
    expect(count(target)).toBe('200');
    expect(more(target)).toBe('Showing 200. More exist; total unknown.');
  });

  it('unknown total + not truncated: just the count, no continuation line', () => {
    comp = mount(PreviewSection, { target, props: { title: 'Observed runtime', total: null, count: 20, truncated: false } });
    expect(count(target)).toBe('20');
    expect((target.textContent || '')).not.toMatch(/\bof\b/);
    expect(target.querySelector('[data-testid="preview-more"]')).toBeNull();
  });
});

// SECTION 7: this banner is the only place a product page admits its numbers are
// short, and it sits on pages that ALSO badge a health state of their own. It used to
// print the knowledge level -- "Source unavailable" -- which on a source page was the
// same three words the header used, one line apart, about two different things.
describe('KnowledgeBanner names its own subject', () => {
  const k = (level: string, sources: Array<{ status: string }>) =>
    snapshotKnowledge({ completeness: level, sources });

  it('attributes the gap to a count of sources, never to a bare status word', () => {
    comp = mount(KnowledgeBanner, {
      target,
      props: { knowledge: k('partial', [{ status: 'available' }, { status: 'unavailable' }]), noun: 'page' },
    });
    const text = (target.textContent || '').replace(/\s+/g, ' ').trim();
    expect(text).toBe('The fleet snapshot is missing data. 1 data source is unavailable, so this page may be incomplete.');
    // The old wording, which said nothing about WHOSE source.
    expect(text).not.toContain('Source unavailable');
  });

  it('is announced, and does not signal by colour alone', () => {
    comp = mount(KnowledgeBanner, { target, props: { knowledge: k('partial', [{ status: 'stale' }]), noun: 'list' } });
    const el = target.querySelector('.knowledge') as HTMLElement;
    expect(el.getAttribute('role')).toBe('status');
    expect(el.className).toContain('tone-warn');
    expect(el.textContent).toContain('1 data source is stale'); // the tone is never the only carrier
  });

  it('falls back to the snapshot\'s own words when no source reported a problem', () => {
    // Completeness can be partial, or unstated, for reasons that belong to no single
    // source. Blaming "0 data sources" would be worse than saying what we actually know.
    comp = mount(KnowledgeBanner, { target, props: { knowledge: k('partial', [{ status: 'available' }]), noun: 'page' } });
    expect((target.textContent || '').replace(/\s+/g, ' ')).toContain('It reports itself partial, so this page may be incomplete.');
    unmount(comp); comp = null;

    comp = mount(KnowledgeBanner, { target, props: { knowledge: snapshotKnowledge(null), noun: 'page' } });
    expect((target.textContent || '').replace(/\s+/g, ' ')).toContain('It did not report how complete it is, so this page may be incomplete.');
  });
});

describe('OwnershipFact', () => {
  const norm = () => (target.textContent || '').replace(/\s+/g, ' ').trim();
  const owner = { kind: 'owner', key: 'team/a', label: 'team/a', href: '/fleet/owners/team%2Fa' };

  // What the revision and target pages pass: no new props, so nothing may change there.
  it('renders the three existing states as before when given only ownership', () => {
    comp = mount(OwnershipFact, { target, props: { ownership: { declared: false } } });
    expect(norm()).toBe('No declared owner');
    expect(target.querySelector('a')).toBeNull();
    unmount(comp);
    comp = mount(OwnershipFact, { target, props: { ownership: { declared: true, ref: owner } } });
    expect(target.querySelector('a')?.getAttribute('href')).toBe('#/fleet/owners/team%2Fa');
    expect(norm()).not.toContain('Declared in');
    unmount(comp);
    comp = mount(OwnershipFact, { target, props: { ownership: { declared: true } } });
    expect(norm()).toBe('Ownership declared No Team or DRI identity');
    unmount(comp);
    // Unknown without a destination stays text.
    comp = mount(OwnershipFact, { target, props: { ownership: { declared: false, unknown: true } } });
    expect(norm()).toBe('Owner unknown');
    expect(target.querySelector('a')).toBeNull();
  });

  it('links only the unowned states to unownedHref', () => {
    comp = mount(OwnershipFact, { target, props: { ownership: { declared: false }, unownedHref: '#/x' } });
    expect(target.querySelector('a')?.getAttribute('href')).toBe('#/x');
    unmount(comp);
    comp = mount(OwnershipFact, { target, props: { ownership: { declared: false, unknown: true }, unownedHref: '#/x' } });
    expect(target.querySelector('a')?.textContent).toBe('Owner unknown');
    unmount(comp);
    comp = mount(OwnershipFact, { target, props: { ownership: { declared: true }, unownedHref: '#/x' } });
    expect(target.querySelector('a')).toBeNull();
  });
});

describe('RelationshipList — fine-grained edges are service-scoped, never Unknown', () => {
  // A revision page's dependency is FINE-GRAINED scope: the backend deliberately sends
  // no edge-scope `difference` there (pkg/fleet/detail.go revisionEdges) and sends the
  // service-scoped verdict as observationScope + serviceCorroboration instead. Rendering
  // the absent difference verbatim printed "Unknown" over a relationship the fleet had
  // in fact corroborated.
  const fineGrained = {
    id: 'a|b', relation: 'dependency',
    from: { kind: 'service', key: 'd/a', label: 'a' },
    to: { kind: 'service', key: 'd/b', label: 'b' },
    expected: true, observed: false, provenance: 'declared',
    observationScope: 'service', serviceCorroboration: 'matched',
    declaredClaims: { total: 1, count: 1, truncated: false, items: [{ required: true }] },
  };

  it('renders the service-scoped corroboration, not an edge-scope verdict', () => {
    comp = mount(RelationshipList, { target, props: { items: [fineGrained], showClaims: true } });
    expect(target.textContent).not.toMatch(/Unknown/);
    expect(target.textContent).toMatch(/Service traffic corroborates it/);
  });

  it('still renders a merged service edge\'s own difference verdict', () => {
    comp = mount(RelationshipList, { target, props: { items: [{ ...fineGrained, observationScope: undefined, serviceCorroboration: undefined, difference: 'matched' }] } });
    expect(target.textContent).toMatch(/Matched/);
  });
});

describe('FindingList provenance', () => {
  it('says which collector saw each finding, in plain words', () => {
    const f = (collector?: string) => ({ code: 'INTERFACE_ABSENT', severity: 'error', message: 'm',
      evidenceRefs: { total: 1, count: 1, truncated: false, items: [collector ? { source: 'k8s', collector } : { source: 'k8s' }] } });
    comp = mount(FindingList, { target, props: { items: [f('k8s-observer+ebpf'), f()] } });
    const metas = [...target.querySelectorAll('.f-meta')].map((m) => m.textContent ?? '');
    expect(metas[0]).toContain('seen by: Kubernetes + kernel');
    expect(metas[1]).not.toContain('seen by');
  });

  it('names each finding by the code a CLI or an agent reads', () => {
    comp = mount(FindingList, { target, props: { items: [{ code: 'HEALTH_FAILING', severity: 'unknown', message: 'm' }] } });
    const code = target.querySelector('.f-meta .f-code');
    expect(code?.textContent).toBe('HEALTH_FAILING');
    expect(code?.querySelector('bdi')).not.toBeNull();
  });
});

describe('PageHeader', () => {
  const age = () => target.querySelector('[data-testid="snapshot-age"]')?.textContent?.trim();
  it('says a page turn is loading, over a poll in flight', () => {
    comp = mount(PageHeader, { target, props: { title: 'Services', revalidating: true, paging: true } });
    expect(age()).toBe('Loading another page…');
  });
  it('says a poll is checking when no page turn is in flight', () => {
    comp = mount(PageHeader, { target, props: { title: 'Services', revalidating: true, asOf: '2026-11-29T10:00:00Z' } });
    expect(age()).toBe('Checking for changes…');
  });
  it('adds no line for a poll on a page with no age, so a live tick moves nothing', () => {
    comp = mount(PageHeader, { target, props: { title: 'Change', revalidating: true } });
    expect(age()).toBeUndefined();
  });
  it('marks an inferred entity name with its source beside the title', () => {
    comp = mount(PageHeader, { target, props: { ref: { kind: 'service', key: 'd/payments', label: 'payments', nameInferred: { field: 'service.name', value: 'payments', source: 'chart/Chart.yaml:2' } } } });
    expect(target.querySelector('[data-testid="page-name-inferred"]')?.textContent).toContain('Name inferred from chart/Chart.yaml:2');
    expect(target.querySelector('h1')?.textContent).toBe('payments');
  });
  it('marks no declared name', () => {
    comp = mount(PageHeader, { target, props: { ref: { kind: 'service', key: 'd/payments', label: 'payments' } } });
    expect(target.querySelector('[data-testid="page-name-inferred"]')).toBeNull();
  });
});

describe('SchemaContent', () => {
  it('says how many properties a truncated schema leaves out', () => {
    comp = mount(SchemaContent, { target, props: { content: { properties: [{ key: 'a', type: 'string', value: '' }], total: 250, truncated: true } } });
    expect(target.textContent).toContain('1 of 250 properties');
    expect(target.textContent).toContain('Showing 1 of 250 properties.');
  });

  it('tells an empty schema apart from an unreadable one', () => {
    comp = mount(SchemaContent, { target, props: { content: { properties: [], total: 0, truncated: false } } });
    expect(target.textContent).toContain('The schema declares no properties.');
    expect(target.textContent).not.toContain('Content unavailable');
  });
});

describe('BundleProvenance', () => {
  it('never shows verified without the signer', () => {
    comp = mount(BundleProvenance, { target, props: { bundle: { source: 'oci', checkedAt: '', signature: { status: 'verified', bundles: 1 }, referrers: { items: [], count: 0, total: 0, truncated: false } } } });
    expect(target.textContent).not.toContain('Verified');
    expect(target.querySelector('.tone-ok')).toBeNull();
  });

  it('names the expected signer of an unverified signature, never as its signer', () => {
    comp = mount(BundleProvenance, { target, props: { bundle: { source: 'oci', checkedAt: '', signature: { status: 'unverified', expectedSigner: 'ci@org', expectedIssuer: 'https://iss', bundles: 1 }, referrers: { items: [], count: 0, total: 0, truncated: false } } } });
    expect(target.textContent).toContain('Expected signerci@org');
    expect(target.textContent).toContain('Expected issuerhttps://iss');
    expect(target.textContent).not.toMatch(/(^|[^d])Signerci@org/);
  });

  it('does not count signature bundles it could not list', () => {
    comp = mount(BundleProvenance, { target, props: { bundle: { source: 'oci', checkedAt: '', referrersUnavailable: 'registry down', signature: { status: 'unknown', bundles: 0, reason: 'registry down' }, referrers: { items: [], count: 0, total: 0, truncated: false } } } });
    expect(target.textContent).toContain('Signature bundlesUnknown');
    expect(target.textContent).not.toContain('Signature bundles0');
  });

  it('says once what the signature was checked against, the reason in the mark, inferred muted', () => {
    const bundle = (source: string) => ({ source: 'oci', checkedAt: '', signature: { status: source === 'inferred' ? 'unknown' : 'verified', signer: 'https://github.com/acme/pay/.github/workflows/ci.yml@refs/heads/main', source, reason: `why ${source}`, bundles: 1 }, referrers: { items: [], count: 0, total: 0, truncated: false } });
    comp = mount(BundleProvenance, { target, props: { bundle: bundle('rule') } });
    const row = target.querySelector('[data-testid="bundle-checked-against"]') as HTMLElement;
    expect(row.textContent).toContain('Checked againstrule');
    expect(row.querySelectorAll('.prov-mark').length).toBe(1);
    expect(row.textContent).toContain('why rule');
    expect(row.classList.contains('bp-muted')).toBe(false);
    expect(target.textContent).toContain('Signed by https://github.com/acme/pay/.github/workflows/ci.yml@refs/heads/main');
    // The signer is named once in the card.
    expect(target.textContent?.split('https://github.com/acme/pay/.github/workflows/ci.yml@refs/heads/main').length).toBe(2);
    unmount(comp); comp = null; target.innerHTML = '';
    comp = mount(BundleProvenance, { target, props: { bundle: bundle('inferred') } });
    const inferred = target.querySelector('[data-testid="bundle-checked-against"]') as HTMLElement;
    expect(inferred.classList.contains('bp-muted')).toBe(true);
    expect(inferred.textContent).toContain('no installation rule was read');
  });
});

// C6/section 9: every identity is isolated in <bdi>, so a name carrying a right-to-left
// override cannot reorder the text around it.
describe('identity renderers isolate the name', () => {
  it('wraps the label and each context bit of an entity in <bdi>', () => {
    const label = 'svc‮gnp.exe';
    comp = mount(EntityIdentity, { target, props: { ref: { kind: 'service', key: `d/${label}`, label, domain: 'domain-a' } } });
    const bdi = target.querySelector('.ei-label bdi');
    expect(bdi?.textContent).toBe(label);
    expect(target.querySelectorAll('.ei-context bdi').length).toBeGreaterThan(0);
  });

  it('wraps every breadcrumb label in <bdi>', () => {
    const label = 'svc‮gnp.exe';
    comp = mount(Breadcrumbs, { target, props: { trail: [{ label: 'Services', href: '#/services' }, { label }] } });
    expect([...target.querySelectorAll('bdi')].map((b) => b.textContent)).toEqual(['Services', label]);
  });

  it('wraps the graph drawer name in <bdi>', () => {
    const name = 'svc‮gnp.exe';
    comp = mount(NodeDrawer, { target, props: { data: { name, external: true, dependencies: [], dependents: [] } } });
    expect(target.querySelector('.drawer-name bdi')?.textContent).toBe(name);
  });
});

// pactoVersion 2.5: a service whose name no revision declares carries nameInferred.
// The services list, search results and every other entity link render through
// EntityIdentity, so the chip shows wherever the name does.
describe('EntityIdentity — an inferred service name', () => {
  let target: HTMLElement;
  let comp: ReturnType<typeof mount> | null = null;
  beforeEach(() => { target = document.createElement('div'); document.body.appendChild(target); });
  afterEach(() => { if (comp) { unmount(comp); comp = null; } document.body.removeChild(target); });

  it('marks an inferred name with its source', () => {
    comp = mount(EntityIdentity, { target, props: { ref: { kind: 'service', key: 'd/payments', label: 'payments', nameInferred: { field: 'service.name', value: 'payments', source: 'chart/Chart.yaml:2' } } } });
    const chip = target.querySelector('[data-testid="name-inferred"]');
    expect(chip?.textContent).toContain('inferred name');
    expect(target.textContent).toContain('Name inferred from chart/Chart.yaml:2');
  });

  it('shows no chip for a declared name', () => {
    comp = mount(EntityIdentity, { target, props: { ref: { kind: 'service', key: 'd/payments', label: 'payments' } } });
    expect(target.querySelector('[data-testid="name-inferred"]')).toBeNull();
  });
});

describe('inService — a revision with no declared version', () => {
  it('reads "Version not declared" on its own service page', () => {
    expect(inService({ kind: 'revision', key: 'd/n@sha256:1', label: 'newsletter-service' }, 'newsletter-service').label).toBe('Version not declared');
    expect(inService({ kind: 'revision', key: 'd/n@sha256:1', label: 'newsletter-service 1.0.0' }, 'newsletter-service').label).toBe('1.0.0');
    expect(inService({ kind: 'service', key: 'd/n', label: 'newsletter-service' }, 'newsletter-service').label).toBe('newsletter-service');
  });
});

describe('RelationshipList — minimal contract claims', () => {
  let target: HTMLElement;
  let comp: ReturnType<typeof mount> | null = null;
  beforeEach(() => { target = document.createElement('div'); document.body.appendChild(target); });
  afterEach(() => { if (comp) { unmount(comp); comp = null; } document.body.removeChild(target); });
  const edge = (claim: Record<string, unknown>) => ({
    id: 'e1', from: { kind: 'revision', key: 'd/a@sha256:1', label: 'a 1.0.0' }, to: { kind: 'service', key: 'd/payments', label: 'payments' },
    relation: 'dependency', difference: 'matched', declaredClaims: { total: 1, count: 1, truncated: false, items: [claim] },
  });

  it('unknown range is unverified', () => {
    // A backend that still said satisfied must not paint an undeclared range as in range.
    comp = mount(RelationshipList, { target, props: { items: [edge({ requestedRef: 'oci://r/payments', required: true, compatibility: 'unknown', rangeStatus: 'satisfied' })], showClaims: true } });
    const claim = target.querySelector('.rel-claim')!;
    expect(claim.textContent).toContain('Range not declared');
    expect(claim.textContent).not.toContain('In range');
    expect(claim.querySelector('.tag')?.className).toContain('tone-neutral');
  });

  it('name from ref', () => {
    comp = mount(RelationshipList, { target, props: { items: [edge({ requestedRef: 'oci://r/payments:1.0.0', required: true, compatibility: '^1.0.0', nameFromRef: true })], showClaims: true } });
    expect(target.querySelector('[data-testid="name-from-ref"]')?.textContent).toContain('name from ref');
  });
});

describe('RelationshipList — inferred provider range', () => {
  let target: HTMLElement;
  let comp: ReturnType<typeof mount> | null = null;
  beforeEach(() => { target = document.createElement('div'); document.body.appendChild(target); });
  afterEach(() => { if (comp) { unmount(comp); comp = null; } document.body.removeChild(target); });

  it('names the reason in the range badge title', () => {
    const claim = { requestedRef: 'oci://r/pacto-inferred/stripe', required: true, compatibility: '^2023.10', rangeStatus: 'unknown', rangeReason: 'INFERRED_PROVIDER' };
    const e = { id: 'e1', from: { kind: 'revision', key: 'd/a@sha256:1', label: 'a 1.0.0' }, to: { kind: 'external', key: 'stripe', label: 'stripe' }, relation: 'dependency', difference: 'matched', declaredClaims: { total: 1, count: 1, truncated: false, items: [claim] } };
    comp = mount(RelationshipList, { target, props: { items: [e], showClaims: true } });
    const badge = target.querySelector('.rel-claim .tag')!;
    expect(badge.textContent).toContain('Range unknown');
    expect(badge.getAttribute('title')).toBe('Unverified: inferred contract');
  });
});
