// The Timeline (#600 M16 phase 5): sentence rows that expand to before and after, the digest and the signature chain;
// an embedded Timeline (a page's Audit log section) lists exactly what the Audit log lists for the same filter; When has
// a Yesterday preset and More filters folds registry, signature, object and action.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Timeline from './Timeline.svelte';
import TimelineFilters from './TimelineFilters.svelte';
import AuditSection from './AuditSection.svelte';
import AudStrip from '../views/ops/AudStrip.svelte';
import { api } from '../../lib/api.ts';
import { forget } from '../data/core.ts';
import { auditQuery, readAuditPage } from '../data/api/ops.ts';
import type { AuditEvent } from '../data/api/audit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); forget(); location.hash = ''; });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const put = (C: unknown, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C as never, { target: d, props: props as never })); flushSync(); return d; };
const ev = (i: number, o: Partial<AuditEvent>): AuditEvent => ({ digest: `sha256:${String(i).padStart(64, '0')}`, time: `2026-12-${String(10 - (i % 9)).padStart(2, '0')}T10:00:00Z`, actor: 'alice@example.com', action: 'promoted', object: 'payments-service', kind: 'application/vnd.pacto.decision.v1', registry: 'r', repository: 'pacto/payments-service', verdict: 'verified', label: 'revision not named', tags: [], words: o.action ?? 'promoted', ...o });
// newest first, as the server orders them
const ALL: AuditEvent[] = [
  ev(1, { action: 'approved', environment: 'prod', tags: ['2.2.0'], version: '2.2.0' }), ev(2, { object: 'chargebacks-service', environment: 'prod', tags: ['1.3.0'], version: '1.3.0' }),
  ev(3, { action: 'promoted', environment: 'test', tags: ['2.2.0'], version: '2.2.0' }), ev(4, { action: 'approved', environment: 'prod', tags: ['2.1.3'], version: '2.1.3' }),
  ev(5, { action: 'refused', environment: 'prod', code: 'ReadinessBelowMinimum', tags: ['2.1.2'], version: '2.1.2' }), ev(6, { environment: 'prod', tags: ['2.1.1'], version: '2.1.1' }),
  ev(7, { environment: 'prod', tags: ['2.1.0'], version: '2.1.0' }), ev(8, { actor: 'agent:pay-agent', environment: 'prod', tags: ['2.0.0'], version: '2.0.0' }),
];
// the server's filter: object, environment and match, newest first, cut at the limit
const serve = () => vi.spyOn(api, 'audit').mockImplementation(async (q0) => { const q = (q0 ?? {}) as Record<string, unknown>;
  const ob = q.object as string[] | undefined, en = q.environment as string[] | undefined, m = q.match as string | undefined;
  const ev2 = ALL.filter((e) => (!ob || ob.includes(e.object!)) && (!en || en.includes(e.environment!)) && (!m || (e.tags ?? []).some((t) => `${e.object}@${t}`.includes(m))));
  return { events: ev2.slice(0, (q.limit as number) ?? 25), total: ev2.length, hidden: 0, registries: [{ registry: 'r', state: 'read', events: ev2.length }], facets: { actions: [], actors: [], kinds: [], objects: [], registries: [], verdicts: [] }, buckets: [], completeness: 'complete' } as never;
});
const sentences = (d: Element) => [...d.querySelectorAll('.aud-e .aud-l1')].map((e) => e.textContent!.trim());

describe('Timeline', () => {
  it('reads each event as a sentence that expands to before and after, the digest and the signature chain', () => {
    const d = put(Timeline, { events: ALL.filter((e) => e.object === 'payments-service') });
    expect(sentences(d)[0]).toBe('alice@example.com approved payments-service 2.2.0 · prod');
    const det = d.querySelector('.aud-e details.aud-g')!;
    expect(det.hasAttribute('open')).toBe(false);
    expect(det.textContent, 'the same version twice is no before and after').not.toContain('Before and after');
    const second = d.querySelectorAll('.aud-e details.aud-g')[1];
    expect(second.textContent).toContain('2.1.3 → 2.2.0');
    expect(det.querySelector('[data-copy]')!.getAttribute('data-copy')).toBe(ALL[0].digest);
    expect(det.querySelector<HTMLAnchorElement>('a.aud-z')!.getAttribute('href')).toBe(`#/audit?view=chain&focus=${encodeURIComponent(ALL[0].digest)}&show=all`);
    // a refusal's code is a machine string: it sits under Details, never in the sentence
    const refused = [...d.querySelectorAll('.aud-e')].find((r) => r.querySelector('.aud-code'))!;
    expect(refused.querySelector('.aud-l1')!.textContent).not.toContain('ReadinessBelowMinimum');
    expect(refused.querySelector<HTMLElement>('details .aud-code')!.dataset.code).toBe('ReadinessBelowMinimum');
  });

  it('an embedded Timeline equals the Audit log for the same filter', async () => {
    const audit = serve();
    location.hash = '#/services/payments-service';
    const sec = put(AuditSection, { objs: ['payments-service'], ref: 'service/payments-service', env: 'prod', read: true });
    await settle();
    const embedded = sentences(sec);
    expect(embedded.length, 'the section is quiet: the newest three').toBe(3);
    // the section's own link opens the Audit log on the same filter; the Audit log reads it and draws the same rows
    const href = [...sec.querySelectorAll('a')].find((a) => a.textContent === 'Open in Audit log')!.getAttribute('href')!;
    const q = auditQuery(new URLSearchParams(href.split('?')[1]));
    const { page } = await readAuditPage(q, 1);
    location.hash = href;
    const log = put(Timeline, { events: page.events, total: page.total, per: 25 });
    expect(sentences(log).slice(0, embedded.length)).toEqual(embedded);
    const [a, b] = audit.mock.calls.map(([x]) => { const { limit: _l, ...rest } = x as Record<string, unknown>; return rest; });
    expect(b).toEqual(a);
  });

  it('filters by Who, Where and When with a Yesterday preset, and folds registry, signature, object and action', () => {
    const now = new Date(2026, 11, 11, 15, 30).getTime();
    const y = auditQuery(new URLSearchParams('range=yesterday'), now);
    expect([y.since, y.until]).toEqual([new Date(2026, 11, 10).toISOString(), new Date(2026, 11, 11).toISOString()]);
    location.hash = '#/audit';
    const page = { facets: { actions: [], actors: [{ value: 'alice@example.com', count: 3 }], kinds: [], objects: [], registries: [], verdicts: [] }, registries: [] } as never;
    const d = put(TimelineFilters, { page, q: new URLSearchParams(''), events: ALL });
    const top = [...d.querySelectorAll('.tl-f > .lbx, .tl-f > [class*=lbx]')];
    expect(top.length).toBeGreaterThan(0);
    const more = d.querySelector('details.tl-more')!;
    expect(more.hasAttribute('open')).toBe(false);
    // R10-36: a filter with fewer than two values to choose is not offered (the one-option Type filter); Signature always has its states
    for (const id of ['af-sig']) expect(more.querySelector(`#${id}, [id^="${id}"]`), id).not.toBeNull();
    for (const id of ['af-reg', 'af-type', 'af-act', 'af-obj']) expect(more.querySelector(`#${id}, [id^="${id}"]:not([id^="af-actor"])`), `${id} has no two values`).toBeNull();
    const two = put(TimelineFilters, { page: { ...(page as object), facets: { ...(page as { facets: object }).facets, kinds: [{ value: 'a', count: 1 }, { value: 'b', count: 2 }], actions: [{ value: 'published', count: 1 }] } } as never, q: new URLSearchParams(''), events: ALL });
    expect(two.querySelector('[id^="af-type"]'), 'two object types: offered').not.toBeNull();
    expect(two.querySelector('[id^="af-act"]:not([id^="af-actor"])'), 'one action: not offered').toBeNull();
    for (const id of ['af-actor', 'af-env', 'af-time']) expect(more.querySelector(`#${id}, [id^="${id}"]`), id).toBeNull();
    expect(d.querySelector('input[data-f="q"]')).not.toBeNull();
  });

  it('W10: Where lists the environments the events name, as the server counts them, even when no event read names one', () => {
    location.hash = '#/audit';
    const page = { facets: { actions: [], actors: [], kinds: [], objects: [], registries: [], verdicts: [], environments: [{ value: 'prod', count: 31 }, { value: 'test', count: 12 }] }, registries: [] } as never;
    const d = put(TimelineFilters, { page, q: new URLSearchParams(''), events: [] });
    expect([...d.querySelectorAll('[data-lbx="af-env"] li[role=option]:not([data-every])')].map((o) => o.getAttribute('data-v'))).toEqual(['prod', 'test']);
  });

  it('searches as you type, once the typing pauses (cold test 2, C9)', () => {
    vi.useFakeTimers();
    try {
      location.hash = '#/audit?ap=3';
      const page = { facets: { actions: [], actors: [], kinds: [], objects: [], registries: [], verdicts: [] }, registries: [] } as never;
      const d = put(TimelineFilters, { page, q: new URLSearchParams(''), events: ALL });
      const i = d.querySelector<HTMLInputElement>('input[data-f="q"]')!;
      for (const v of ['pay', 'payments-web']) { i.value = v; i.dispatchEvent(new Event('input', { bubbles: true })); vi.advanceTimersByTime(100); }
      expect(location.hash, 'not on every key').toBe('#/audit?ap=3');
      vi.advanceTimersByTime(400);
      expect(location.hash).toBe('#/audit?q=payments-web');
    } finally { vi.useRealTimers(); }
  });
  it('draws one day of events as a bar of capped width, never one that fills the chart (cold test 2, C9)', () => {
    const page = { total: 1, buckets: [{ day: '2026-11-23T00:00:00Z', count: 1, actions: [{ value: 'published', count: 1 }], groups: [{ value: 'pub', count: 1 }] }] } as never;
    const d = put(AudStrip, { page, lo: 0, hi: Date.now(), rangeTxt: 'any time' });
    const bar = d.querySelector<SVGRectElement>('.aud-d rect:not(.aud-hit)')!;
    expect(+bar.getAttribute('width')!).toBeLessThanOrEqual(40);
  });
});
