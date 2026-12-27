import { describe, it, expect } from 'vitest';
import {
  snapshotKnowledge, classifyError, decideViewState, allClearAllowed, degradedSourceSummary, watchedScope, scopeLabels,
} from './knowledgeState.ts';
import { ApiError, SchemaCompatibilityError, ApiContractError } from './api.ts';

describe('snapshotKnowledge', () => {
  it('reports complete when completeness=complete and all sources available', () => {
    const k = snapshotKnowledge({ completeness: 'complete', sourceCounts: { total: 2, available: 2, partial: 0, stale: 0, unavailable: 0 } });
    expect(k.level).toBe('complete');
    expect(k.incomplete).toBe(false);
  });

  it('is incomplete (unknown) with no meta', () => {
    const k = snapshotKnowledge(null);
    expect(k.level).toBe('unknown');
    expect(k.incomplete).toBe(true);
  });

  it('takes the strictest source signal over the declared completeness', () => {
    // Declared "complete" but a source is unavailable -> the strict signal wins.
    const k = snapshotKnowledge({ completeness: 'complete', sourceCounts: { total: 2, available: 1, partial: 0, stale: 0, unavailable: 1 } });
    expect(k.level).toBe('unavailable');
    expect(k.unavailableSources).toBe(1);
    expect(k.incomplete).toBe(true);
  });

  it('orders unavailable > stale > partial', () => {
    expect(snapshotKnowledge({ sourceCounts: { total: 2, available: 0, partial: 1, stale: 1, unavailable: 0 } }).level).toBe('stale');
    expect(snapshotKnowledge({ sourceCounts: { total: 2, available: 0, partial: 0, stale: 1, unavailable: 1 } }).level).toBe('unavailable');
    expect(snapshotKnowledge({ sourceCounts: { total: 1, available: 0, partial: 1, stale: 0, unavailable: 0 } }).level).toBe('partial');
  });

  it('reflects a partial completeness even when no single source is degraded', () => {
    const k = snapshotKnowledge({ completeness: 'partial', sourceCounts: { total: 1, available: 1, partial: 0, stale: 0, unavailable: 0 } });
    expect(k.level).toBe('partial');
    expect(k.incomplete).toBe(true);
  });

  it('models a fully-understood empty snapshot as `empty`, NOT unknown/incomplete', () => {
    // Backend `empty` completeness: every source healthy, no record exists.
    const k = snapshotKnowledge({ completeness: 'empty', sourceCounts: { total: 2, available: 2, partial: 0, stale: 0, unavailable: 0 } });
    expect(k.level).toBe('empty');
    expect(k.incomplete).toBe(false); // complete knowledge; there is simply nothing
    expect(k.degradedSources).toBe(0);
  });

  it('distinguishes empty (no records, known) from unknown (no meta)', () => {
    expect(snapshotKnowledge({ completeness: 'empty', sourceCounts: { total: 1, available: 1, partial: 0, stale: 0, unavailable: 0 } }).level).toBe('empty');
    expect(snapshotKnowledge(null).level).toBe('unknown');
  });

  it('a degraded source still wins over an `empty` completeness (cannot confirm empty)', () => {
    const k = snapshotKnowledge({ completeness: 'empty', sourceCounts: { total: 1, available: 0, partial: 0, stale: 0, unavailable: 1 } });
    expect(k.level).toBe('unavailable');
    expect(k.incomplete).toBe(true);
  });
});

/**
 * THE PREVIEW IS NOT THE POPULATION.
 *
 * `meta.sources` is capped at MaxMetaSources (50) and, past the cap, deliberately
 * keeps the LEAST healthy first. `meta.sourceCounts` is the backend's tally over
 * every source the snapshot holds. Counting the preview answers "how bad is the
 * worst 50" while looking like an answer to "how bad is the fleet", and the two
 * numbers then appear on the SAME page: the Data sources tally reads 60 unavailable
 * and the caveat above it reads 50.
 *
 * The counterexample only bites when a single health BUCKET is larger than the cap.
 * A fleet of 60 healthy sources and one outage survives the cut intact, which is why
 * the shape below is 60 unavailable and 1 available rather than the other way round.
 */
describe('snapshotKnowledge over the COMPLETE source population', () => {
  const CAP = 50;
  const preview = (status: string, n = CAP) => Array.from({ length: n }, () => ({ status }));

  // A. sourceCounts present, preview truncated -> the complete tally wins.
  it('counts the whole population, not the 50 sources the meta had room for', () => {
    const k = snapshotKnowledge({
      completeness: 'partial',
      sources: preview('unavailable'),
      sourcesTruncated: true,
      sourceCounts: { total: 61, available: 1, partial: 0, stale: 0, unavailable: 60 },
    });
    expect(k.unavailableSources).toBe(60);
    expect(k.countsBounded).toBe(false);
    expect(k.level).toBe('unavailable');
    // The sentence the banner prints is the one the tally beside it prints.
    expect(degradedSourceSummary(k)).toBe('60 data sources are unavailable');
  });

  it('cannot disagree with the tally when several buckets overflow the preview', () => {
    // 5 unavailable + 60 stale + 55 partial = 120 degraded of 121, and the preview can
    // only carry 50 of them -- all unavailable and stale, none partial. Reading the
    // preview would report "5 unavailable and 45 stale" and lose 55 partial sources.
    const counts = { total: 121, available: 1, partial: 55, stale: 60, unavailable: 5 };
    const k = snapshotKnowledge({
      completeness: 'partial', sources: preview('stale'), sourcesTruncated: true, sourceCounts: counts,
    });
    expect([k.unavailableSources, k.staleSources, k.degradedSources]).toEqual([5, 60, 55]);
    expect(k.level).toBe('unavailable');
    expect(degradedSourceSummary(k))
      .toBe('5 data sources are unavailable, 60 are stale and 55 are partial');
  });

  it('reads the strictest level off the tally even when the preview never saw it', () => {
    // The preview is 50 partial sources; the one unavailable source is past the cut in
    // this (deliberately adversarial) payload. The level is still the worst of the
    // population, because the population is what was counted.
    const k = snapshotKnowledge({
      completeness: 'complete',
      sources: preview('partial'),
      sourcesTruncated: true,
      sourceCounts: { total: 60, available: 0, partial: 59, stale: 0, unavailable: 1 },
    });
    expect(k.level).toBe('unavailable');
    expect(k.incomplete).toBe(true);
  });

  it('a healthy tally is complete knowledge, however many sources there are', () => {
    const k = snapshotKnowledge({
      completeness: 'complete', sources: preview('available'), sourcesTruncated: true,
      sourceCounts: { total: 61, available: 61, partial: 0, stale: 0, unavailable: 0 },
    });
    expect(k.level).toBe('complete');
    expect(k.incomplete).toBe(false);
    expect(degradedSourceSummary(k)).toBe('');
  });

  // B. The tally is the server's, always answered (ProductMeta.sourceCounts): an answer without it is never recounted from
  // the preview, it says its counts are bounded and reads the declared completeness alone.
  it('never recounts the preview when the backend sent no tally', () => {
    const k = snapshotKnowledge({ completeness: 'partial', sources: preview('unavailable', 2) });
    expect([k.unavailableSources, k.staleSources]).toEqual([0, 0]);
    expect(k.countsBounded).toBe(true);
    expect(k.level).toBe('partial');
  });
});

describe('classifyError', () => {
  it('classifies a 404 as not-found', () => {
    expect(classifyError(new ApiError(404, 'no such entity'))).toBe('not-found');
  });
  it('classifies schema/contract violations as schema-error', () => {
    expect(classifyError(new SchemaCompatibilityError('pacto.dev/other'))).toBe('schema-error');
    expect(classifyError(new ApiContractError('kind/payload mismatch'))).toBe('schema-error');
  });
  it('classifies any other transport failure as backend-error', () => {
    expect(classifyError(new ApiError(500, 'boom'))).toBe('backend-error');
    expect(classifyError(new Error('network down'))).toBe('backend-error');
  });
});

describe('decideViewState', () => {
  const complete = snapshotKnowledge({ completeness: 'complete', sourceCounts: { total: 1, available: 1, partial: 0, stale: 0, unavailable: 0 } });
  const empty = snapshotKnowledge({ completeness: 'empty', sourceCounts: { total: 1, available: 1, partial: 0, stale: 0, unavailable: 0 } });
  const partial = snapshotKnowledge({ sourceCounts: { total: 1, available: 0, partial: 1, stale: 0, unavailable: 0 } });
  const stale = snapshotKnowledge({ sourceCounts: { total: 1, available: 0, partial: 0, stale: 1, unavailable: 0 } });
  const unavailable = snapshotKnowledge({ sourceCounts: { total: 1, available: 0, partial: 0, stale: 0, unavailable: 1 } });

  it('loading takes precedence when there is nothing to show yet', () => {
    expect(decideViewState({ loading: true, itemCount: 0 })).toEqual({ kind: 'loading' });
  });

  // An answer with no items is an answer: a poll over it keeps its empty state, so the
  // page never swaps it for a skeleton and back (#600 P36d).
  it('a poll over an empty answer keeps the empty state, and a failed one says so beside it', () => {
    expect(decideViewState({ loading: true, itemCount: 0, filtered: true, knowledge: complete, answered: true }).kind).toBe('filtered-empty');
    expect(decideViewState({ loading: true, itemCount: 0, knowledge: complete, answered: true }).kind).toBe('empty-fleet');
    const err = new Error('down');
    expect(decideViewState({ loading: false, itemCount: 0, error: err, knowledge: partial, answered: true })).toEqual({ kind: 'empty-unknown', knowledge: partial, refreshError: err });
  });

  // Every product view is polled: App.loadGlobal() advances refreshTick on a timer and
  // each view re-runs its query. If an in-flight refresh outranks the data already on
  // screen, the whole page is replaced by a loading shell every few seconds -- the
  // content disappears, the document shortens and the reader's scroll position is
  // clamped toward the top. Data on hand outranks a request in flight.
  it('a refresh in flight over data already on hand stays ready, never loading', () => {
    const s = decideViewState({ loading: true, itemCount: 3, knowledge: complete });
    expect(s.kind).toBe('ready');
    if (s.kind === 'ready') expect(s.revalidating).toBe(true);
  });

  it('a FAILED refresh over data already on hand stays ready and reports the failure', () => {
    const err = new ApiError(0, 'unreachable');
    const s = decideViewState({ loading: false, itemCount: 3, error: err, knowledge: complete });
    expect(s.kind).toBe('ready');
    if (s.kind === 'ready') expect(s.refreshError).toBe(err);
  });

  it('a 404 on a refresh must not turn a page that HAS data into a not-found screen', () => {
    const s = decideViewState({ loading: false, itemCount: 1, error: new ApiError(404, 'x'), knowledge: complete });
    expect(s.kind).toBe('ready');
  });

  it('ready without a refresh in flight reports neither revalidating nor a refresh error', () => {
    const s = decideViewState({ loading: false, itemCount: 3, knowledge: complete });
    expect(s.kind).toBe('ready');
    if (s.kind === 'ready') {
      expect(s.revalidating).toBeFalsy();
      expect(s.refreshError).toBeFalsy();
    }
  });

  it('surfaces backend/schema/not-found errors distinctly', () => {
    expect(decideViewState({ loading: false, itemCount: 0, error: new ApiError(404, 'x') }).kind).toBe('not-found');
    expect(decideViewState({ loading: false, itemCount: 0, error: new SchemaCompatibilityError('v') }).kind).toBe('schema-error');
    expect(decideViewState({ loading: false, itemCount: 0, error: new ApiError(0, 'unreachable') }).kind).toBe('backend-error');
  });

  it('distinguishes a genuinely empty fleet from filtered-empty', () => {
    expect(decideViewState({ loading: false, itemCount: 0, knowledge: complete }).kind).toBe('empty-fleet');
    expect(decideViewState({ loading: false, itemCount: 0, filtered: true, knowledge: complete }).kind).toBe('filtered-empty');
  });

  it('treats an `empty`-completeness snapshot as a genuine empty fleet, not empty-unknown', () => {
    const s = decideViewState({ loading: false, itemCount: 0, knowledge: empty });
    expect(s.kind).toBe('empty-fleet');
  });

  it('filtered-empty carries the snapshot knowledge so incompleteness is not hidden', () => {
    // Under complete/empty knowledge the caveat is silent, but the knowledge is present.
    const okState = decideViewState({ loading: false, itemCount: 0, filtered: true, knowledge: complete });
    expect(okState.kind).toBe('filtered-empty');
    if (okState.kind === 'filtered-empty') expect(okState.knowledge.incomplete).toBe(false);

    // Under partial / stale / unavailable knowledge the filtered-empty state still
    // carries incomplete knowledge, so the view can show BOTH facts.
    for (const k of [partial, stale, unavailable]) {
      const s = decideViewState({ loading: false, itemCount: 0, filtered: true, knowledge: k });
      expect(s.kind).toBe('filtered-empty');
      if (s.kind === 'filtered-empty') expect(s.knowledge.incomplete).toBe(true);
    }
  });

  it('NEVER treats zero-items-under-incomplete-knowledge as an empty/clear fleet', () => {
    const s = decideViewState({ loading: false, itemCount: 0, knowledge: partial });
    expect(s.kind).toBe('empty-unknown');
    if (s.kind === 'empty-unknown') expect(s.knowledge.incomplete).toBe(true);
  });

  it('reports ready (carrying knowledge) when items are present, even if degraded', () => {
    const s = decideViewState({ loading: false, itemCount: 3, knowledge: partial });
    expect(s.kind).toBe('ready');
    if (s.kind === 'ready') expect(s.knowledge.level).toBe('partial');
  });
});

describe('allClearAllowed (the non-negotiable rule)', () => {
  const complete = snapshotKnowledge({ completeness: 'complete', sourceCounts: { total: 1, available: 1, partial: 0, stale: 0, unavailable: 0 } });
  const partial = snapshotKnowledge({ sourceCounts: { total: 1, available: 0, partial: 1, stale: 0, unavailable: 0 } });
  const unknown = snapshotKnowledge(null);

  it('allows all-clear only under complete knowledge with zero attention', () => {
    expect(allClearAllowed(complete, 0)).toBe(true);
  });
  it('forbids all-clear when there IS attention', () => {
    expect(allClearAllowed(complete, 3)).toBe(false);
  });
  it('forbids all-clear under partial or unknown knowledge, even with zero attention', () => {
    expect(allClearAllowed(partial, 0)).toBe(false);
    expect(allClearAllowed(unknown, 0)).toBe(false);
  });
  it('forbids all-clear with a failing or an unknown health check', () => {
    expect(allClearAllowed(complete, 0, { unavailable: 1 })).toBe(false);
    expect(allClearAllowed(complete, 0, { unknown: 2 })).toBe(false);
    expect(allClearAllowed(complete, 0, { unavailable: 0, unknown: 0 })).toBe(true);
  });
});

describe('degradedSourceSummary (naming WHAT is missing, not just that something is)', () => {
  // the server's tally (ProductMeta.sourceCounts) of each state, as the meta answers it
  const k = (c: { partial?: number; stale?: number; unavailable?: number; available?: number }) => snapshotKnowledge({ completeness: 'partial',
    sourceCounts: { total: (c.available ?? 0) + (c.partial ?? 0) + (c.stale ?? 0) + (c.unavailable ?? 0), available: c.available ?? 0, partial: c.partial ?? 0, stale: c.stale ?? 0, unavailable: c.unavailable ?? 0 } });

  // The caveat this feeds used to read "Source unavailable -- this page may be
  // incomplete" on a page whose own source was Available. Attributing the gap to a
  // COUNT of sources is what makes it unreadable as a claim about the one on screen.
  it('counts the degraded sources by state, worst first', () => {
    expect(degradedSourceSummary(k({ available: 1, unavailable: 1, stale: 1, partial: 1 }))).toBe('1 data source is unavailable, 1 is stale and 1 is partial');
  });

  it('says the noun once and agrees the verb with the count', () => {
    expect(degradedSourceSummary(k({ unavailable: 1 }))).toBe('1 data source is unavailable');
    expect(degradedSourceSummary(k({ stale: 2 })))
      .toBe('2 data sources are stale');
    // The noun is not repeated in the later clauses -- and no serial comma.
    const two = degradedSourceSummary(k({ unavailable: 1, partial: 2 }));
    expect(two).toBe('1 data source is unavailable and 2 are partial');
    expect(two.match(/data source/g)).toHaveLength(1);
    expect(two).not.toContain(', and');
  });

  it('is empty when nothing about the SOURCES is degraded', () => {
    // Completeness can be partial for reasons no source reported. The caller must then
    // fall back to its own wording rather than print an empty accusation.
    expect(degradedSourceSummary(k({ available: 1 }))).toBe('');
    expect(degradedSourceSummary(snapshotKnowledge(null))).toBe('');
  });
});

describe('watchedScope', () => {
  it('watchedScope reads Kubernetes namespaces', () => {
    const s = watchedScope(
      [
        { id: 'k8s', kind: 'kubernetes', status: 'partial', namespaces: ['payments', 'ledger'] },
        { id: 'oci', kind: 'oci', status: 'available', namespaces: ['ignored'] },
      ],
      [{ code: 'K8S_NAMESPACE_UNREADABLE', source: 'k8s', namespace: 'billing', message: 'source k8s could not read namespace billing: forbidden' }],
    );
    expect(s).toEqual({ count: 2, names: ['ledger', 'payments'], unreadable: ['billing'] });
  });

  it('counts namespacesTotal when names were capped or restricted', () => {
    const s = watchedScope([{ id: 'k8s', kind: 'kubernetes', namespaces: ['payments'], namespacesTotal: 3 }]);
    expect(s.count).toBe(3);
    expect(scopeLabels(s.names, s.count)).toEqual(['payments', '2 more']);
  });

  it('is empty when no source is scoped', () => {
    expect(watchedScope([{ id: 'k8s', kind: 'kubernetes', status: 'available' }])).toEqual({ count: 0, names: [], unreadable: [] });
    expect(watchedScope(null)).toEqual({ count: 0, names: [], unreadable: [] });
  });

  it('shows the first 3 and "N more" past 4 names', () => {
    expect(scopeLabels(['a', 'b', 'c', 'd'], 4)).toEqual(['a', 'b', 'c', 'd']);
    expect(scopeLabels([], 3)).toEqual(['none you may read']);
    expect(scopeLabels(['a', 'b', 'c', 'd', 'e', 'f'], 6)).toEqual(['a', 'b', 'c', '3 more']);
  });
});
