import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, tick } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import RevisionFigures from './RevisionFigures.svelte';
// @ts-expect-error — Svelte component has no declaration file
import SourceFigure from './SourceFigure.svelte';
// @ts-expect-error — Svelte component has no declaration file
import OfferingFigure from './OfferingFigure.svelte';
// @ts-expect-error — Svelte component has no declaration file
import OfferingUseFigure from './OfferingUseFigure.svelte';
// @ts-expect-error — Svelte component has no declaration file
import EnvironmentFigure from './EnvironmentFigure.svelte';

// Two renders share figure ids, and jsdom resolves an id selector document-wide, so the
// helpers match the id as an attribute.
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture builder
type Any = any;
const ref = (kind: string, key: string, label = key): Any => ({ kind, key, label, href: `/fleet/${kind}s/${encodeURIComponent(key)}` });

function render(C: Any, props: Any, reduced = false) {
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: reduced && q.includes('reduce'), media: q, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} }));
  const target = document.createElement('div');
  document.body.appendChild(target);
  return { target, c: mount(C, { target, props }) };
}
const settle = async () => { for (let i = 0; i < 5; i++) await tick(); };
const stage = (t: HTMLElement, id: string) => t.querySelector(`[id="fig-${id}"] .fig-stage`)!.innerHTML;
const marks = (t: HTMLElement, id: string) => t.querySelectorAll(`#fig-${id} .mk`).length;

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; sessionStorage.clear(); localStorage.clear(); });

describe('RevisionFigures', () => {
  const props = {
    stages: [{ name: 'structural', status: 'pass' }, { name: 'policy', status: 'fail', reason: 'no owner' }, { name: 'environments', status: 'skip' }],
    revision: {
      version: '2.0.0', previous: ref('revision', 'svc@1', 'svc 1.9.0'), next: null, service: ref('service', 'svc'),
      position: 1, revisions: 214, current: true, serviceTargets: 11, exactTargets: { total: 6 }, inferredTargets: { total: 2 },
      evidenceSources: { total: 5, count: 3, items: [{ ...ref('source', 'edge'), status: 'unavailable', secondary: 'kubernetes' }, { ...ref('source', 'files'), status: 'stale' }, { ...ref('source', 'oci'), status: 'available' }] },
      evidenceSourceCounts: { total: 5, available: 2, stale: 1, unavailable: 1 },
    },
    self: 'svc@2',
  };
  it('walks the validation rail to the same final frame under reduced motion (G2)', async () => {
    const a = render(RevisionFigures, props);
    const b = render(RevisionFigures, props, true);
    await settle();
    expect(stage(b.target, 'validation')).toBe(stage(a.target, 'validation'));
    expect(b.target.textContent).toContain('Step 3 of 3');
    expect(a.target.querySelector('#fig-validation .fig-q')?.textContent).toBe('Where did validation stop?');
    expect(a.target.querySelector('#fig-validation figcaption')?.textContent).toContain('Validation stopped at Policy');
    unmount(a.c); unmount(b.c);
  });
  it('wires each source into the revision in its state\'s style and counts the rest', async () => {
    const { target, c } = render(RevisionFigures, props);
    await settle();
    expect(target.querySelector('#fig-evidence .fig-q')?.textContent).toBe('Where does the evidence about it come from?');
    expect([...target.querySelectorAll('#fig-evidence .evfig-s .nd')].map((n) => n.getAttribute('class')?.match(/t-\w+/)?.[0])).toEqual(['t-err', 't-warn', 't-ok']);
    expect(target.querySelector('#fig-evidence .evfig-s a')?.getAttribute('href')).toBe('#/fleet/sources/edge');
    expect(target.querySelector('#fig-evidence .cnt')?.textContent).toBe('+2');
    // One of the two unnamed sources is current, the other is not: their wire is not solid.
    expect(target.textContent).toContain('not all current');
    expect(target.querySelector('#fig-evidence .hub.t-accent')).toBeTruthy();
    expect(target.querySelector('#fig-evidence figcaption')?.textContent).toContain('1 source is unavailable');
    unmount(c);
  });
  it('draws no evidence figure when no source reports it', async () => {
    const { target, c } = render(RevisionFigures, { ...props, revision: { ...props.revision, evidenceSources: { total: 0 }, revisions: 0 } });
    await settle();
    expect(target.querySelector('#fig-evidence')).toBeNull();
    unmount(c);
  });
  it('draws no rail for a revision never validated', async () => {
    const { target, c } = render(RevisionFigures, { ...props, stages: [] });
    await settle();
    expect(target.querySelector('#fig-validation')).toBeNull();
    unmount(c);
  });
});

describe('SourceFigure', () => {
  it('says an unavailable source reports nothing in this snapshot', async () => {
    const { target, c } = render(SourceFigure, { source: { health: 'unavailable', kind: 'Kubernetes cluster' }, name: 'edge', asOf: 'today' });
    await settle();
    expect(target.querySelector('.nd.t-err')).toBeTruthy();
    expect(target.querySelector('.hub.t-accent')).toBeTruthy();
    expect(target.textContent).toContain('Nothing in this snapshot');
    // That is no report time, so it is never labelled as one.
    expect(target.querySelector('.fig-aside dt')?.textContent).toBe('Reports');
    unmount(c);
  });
  it('counts what a current source reports', async () => {
    const { target, c } = render(SourceFigure, { source: { health: 'available', revisionCount: 1, targetCount: 3 }, name: 'oci' });
    await settle();
    expect(target.textContent).toContain('1 contract revision and 3 operational targets');
    unmount(c);
  });
});

describe('OfferingFigure', () => {
  const provider = (k: string) => ({ service: ref('service', k) });
  it('draws two provider marks, the phase track from the tally and the failed consumers the backend named', async () => {
    const { target, c } = render(OfferingFigure, {
      offering: 'postgres', hidden: 2, providersHref: '#/fleet?groupBy=domain&showing=all&fold=services&offering=postgres',
      providers: { total: 25, count: 3, items: [provider('a'), provider('b'), provider('c')] },
      consumers: { total: 9, range: { satisfied: 6, unsatisfied: 1, unknown: 1, none: 1 }, phases: { requested: 1, provisioning: 1, ready: 5, failed: 4, unknown: 2 },
        phaseConsumers: { requested: 1, provisioning: 1, ready: 2, failed: 4, unknown: 1 },
        failed: { total: 4, count: 3, items: [ref('service', 'x'), ref('service', 'y'), ref('service', 'z')] } },
    });
    await settle();
    // Not reported takes a mark, so the providers fold into one count (G1: 20 marks).
    expect(target.querySelectorAll('.ofig-prov li')).toHaveLength(1);
    expect(target.querySelector('.ofig-prov a[href*="offering=postgres"]')?.textContent).toBe('25 providers');
    expect(target.querySelectorAll('.ph.station')).toHaveLength(6);
    expect(target.querySelectorAll('.ph-chips .chip')).toHaveLength(3);
    // Every phase count and "N more" lists the consumers behind it (T3).
    const more = target.querySelector('.ph-chips > a:not(.chip)') as HTMLAnchorElement;
    expect(more.textContent).toBe('1 more');
    expect(more.getAttribute('aria-label')).toBe('1 more failed consumer');
    expect(more.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&consumes=postgres&phase=failed');
    // A station counts requests; its link says how many consumers the filter lists (C14, T3).
    const ready = target.querySelector('.ph-ready a') as HTMLAnchorElement;
    expect(target.querySelector('.ph-ready [data-nofilter]')?.textContent).toBe('5 · 38%');
    expect(ready.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&consumes=postgres&phase=ready');
    expect(ready.textContent).toBe('2 consumers ready');
    expect(ready.getAttribute('data-lists')).toBe('2');
    const unknown = target.querySelector('.ph-unknown a') as HTMLAnchorElement;
    expect(unknown.getAttribute('href')).toBe('#/fleet?groupBy=domain&showing=all&fold=services&consumes=postgres&phase=unknown');
    expect(unknown.getAttribute('data-lists')).toBe('1');
    expect(target.querySelector('.ph-deleting a')).toBeNull();
    expect(target.querySelector('.ph-deleting [data-nofilter]')?.textContent).toBe('0 · 0%');
    // Hidden consumers are counted, never named: the only names are the ones the backend gave.
    expect([...target.querySelectorAll('#fig-offering a.chip')].map((a) => a.textContent)).toEqual(['x', 'y', 'z']);
    expect(target.querySelector('.ph-unknown .nd.unk')).toBeTruthy();
    expect(target.querySelector('.hub.t-accent')).toBeTruthy();
    expect(target.textContent).toContain('2 consumers, not counted and never named');
    expect(target.textContent).toContain('6 in the accepted range, 1 outside it');
    expect(marks(target, 'offering')).toBeLessThanOrEqual(20);
    unmount(c);
  });
  it('names two providers when every request has a reported phase', async () => {
    const { target, c } = render(OfferingFigure, { offering: 'q', hidden: 0, providersHref: '#', providers: { total: 25, items: [provider('a'), provider('b')] }, consumers: { total: 1, phases: { ready: 1 } } });
    await settle();
    expect([...target.querySelectorAll('.ofig-prov li')].map((l) => l.textContent?.trim())).toEqual(['a', '+2424 more providers']);
    unmount(c);
  });
  it('keeps every phase at 0 and says nobody asked when there are no requests', async () => {
    const { target, c } = render(OfferingFigure, { offering: 'q', hidden: 0, providersHref: '#', providers: { total: 1, items: [provider('a')] }, consumers: { total: 0 } });
    await settle();
    expect(target.querySelectorAll('.ph.station')).toHaveLength(5);
    expect(target.textContent).toContain('No consumer has asked a provider for a resource yet.');
    expect(target.querySelector('.ph-chips')).toBeNull();
    unmount(c);
  });
});

describe('OfferingUseFigure (A6)', () => {
  it('reveals only the current station, with its reported time, and leaves earlier ones at rest', async () => {
    const props = { consumer: 'orders', useKey: 'orders:pg:dependency:0', request: { phase: 'Failed', environment: 'prod', asOf: '2026-11-05T23:13:00Z', verified: false } };
    const a = render(OfferingUseFigure, props);
    const b = render(OfferingUseFigure, props, true);
    await settle();
    expect(a.target.querySelector('.fig-q')?.textContent).toBe('Is the request of orders in prod ready?');
    expect([...a.target.querySelectorAll('.rl-st')].map((s) => s.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'Requested came before', 'Provisioning came before', expect.stringMatching(/^Failed last reported at Nov [56], 2026/),
    ]);
    expect(a.target.querySelector('figcaption')?.textContent).toContain('The report is not signed.');
    // One step: the reduced-motion step-through counts it.
    expect(b.target.textContent).toContain('Step 1 of 1');
    expect(stage(b.target, 'use')).toBe(stage(a.target, 'use'));
    unmount(a.c); unmount(b.c);
  });
  it('draws a request with no trusted phase hatched, and tells no story', async () => {
    const { target, c } = render(OfferingUseFigure, { consumer: 'orders', useKey: 'k', request: { phase: 'Unknown' } }, true);
    await settle();
    expect(target.querySelectorAll('.nd.unk')).toHaveLength(3);
    expect(target.textContent).not.toContain('Step 1');
    expect(target.querySelector('figcaption')?.textContent).toContain('readiness is unknown');
    unmount(c);
  });
  it('shows the suggestion of a request nothing reported on as visible caption text, unless its host already does', async () => {
    const request = { phase: 'Unknown', suggestion: 'Crossplane detected in production: accept its inferred offerings' };
    const a = render(OfferingUseFigure, { consumer: 'orders', useKey: 'k', request }, true);
    const b = render(OfferingUseFigure, { consumer: 'orders', useKey: 'k', request, suggest: false }, true);
    await settle();
    expect(a.target.querySelector('figcaption [data-testid="use-suggestion"]')?.textContent).toBe(request.suggestion);
    expect(b.target.querySelector('[data-testid="use-suggestion"]')).toBeNull();
    unmount(a.c); unmount(b.c);
  });
});

describe('EnvironmentFigure', () => {
  const env = {
    name: 'pr-482', join: 'joined',
    declarations: [{ service: ref('service', 'checkout-web'), revision: ref('revision', 'checkout-web@1', 'checkout-web 0.9.0'), lifetime: 'temporary' }],
    offering: ref('offering', 'environment-vcluster'),
    provisioning: { phase: 'Ready', verified: true },
    cluster: { id: 'uid-1', name: 'pr-482' },
  };
  it('walks declaration, offering revision, composite and member cluster, each opening what it names', async () => {
    const onreport = vi.fn();
    const { target, c } = render(EnvironmentFigure, { environment: env, onreport });
    await settle();
    expect(target.querySelector('#fig-envorigin .fig-q')?.textContent).toBe('Where does this environment come from?');
    const hrefs = [...target.querySelectorAll('#fig-envorigin .rl-st a')].map((a) => a.getAttribute('href'));
    expect(hrefs).toEqual(['#/fleet/revisions/checkout-web%401', '#/fleet/offerings/environment-vcluster', '#/fleet/sources']);
    (target.querySelector('#fig-envorigin .rl-st button') as HTMLButtonElement).click();
    expect(onreport).toHaveBeenCalledOnce();
    expect(target.querySelector('#fig-envorigin figcaption')?.textContent).toContain('its cluster pr-482 joined as a member');
    unmount(c);
  });
  it('opens a ref with no href by its kind and key, as EntityLink does', async () => {
    const { target, c } = render(EnvironmentFigure, { environment: { ...env, offering: { kind: 'offering', key: 'environment-vcluster', label: 'environment-vcluster' } }, onreport: () => {} });
    await settle();
    expect(target.querySelectorAll('#fig-envorigin .rl-st a')[1].getAttribute('href')).toBe('#/fleet/offerings/environment-vcluster');
    unmount(c);
  });
  it('hatches what no record asserts and never links it', async () => {
    const { target, c } = render(EnvironmentFigure, { environment: { ...env, join: 'unknown', cluster: undefined, provisioning: { phase: 'Unknown', verified: false, reason: 'no provisioner reported this environment' } }, onreport: () => {} });
    await settle();
    expect(target.querySelectorAll('#fig-envorigin .rl-off')).toHaveLength(2);
    expect([...target.querySelectorAll('#fig-envorigin .rl-st a')]).toHaveLength(2);
    expect(target.querySelector('#fig-envorigin figcaption')?.textContent).toContain('It stops at environment-vcluster: no provisioner reported this environment');
    unmount(c);
  });
});
