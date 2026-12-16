/**
 * Truthful knowledge-state decision.
 *
 * The dashboard must never turn a lack of knowledge into a claim of health. A
 * partial, stale or degraded snapshot with zero known attention items is NOT the
 * same as "everything is healthy": we simply cannot see everything. This module is
 * the ONE place that decision is made, so no view invents an ad-hoc "All clear"
 * string. Views derive their empty/degraded rendering from these pure functions;
 * ProductEmptyState renders the result.
 *
 * The inputs are structural (not tied to a specific DTO) so the same decision serves
 * the overview, entity search, entity detail and any future list.
 */

import { ApiError, SchemaCompatibilityError, ApiContractError } from './api.ts';

/** The complete-population source tally (Fleet.SourceCounts). */
interface SourceCounts {
  total?: number;
  available?: number;
  partial?: number;
  stale?: number;
  unavailable?: number;
}

/**
 * CompletenessLevel is the worst knowledge level a snapshot's sources imply.
 *
 * `empty` is a DISTINCT level from `unknown`: it is the backend `empty`
 * completeness (all sources healthy, but no record exists), i.e. a fully-understood
 * empty fleet. It is NOT incomplete -- knowledge is complete, there is simply
 * nothing. `unknown` is the opposite: we never received a completeness we could
 * assert (a missing meta), which IS incomplete. Conflating the two would render a
 * confidently-empty fleet as "knowledge unavailable".
 */
export type CompletenessLevel = 'complete' | 'empty' | 'partial' | 'stale' | 'unavailable' | 'unknown';

export interface SnapshotKnowledge {
  level: CompletenessLevel;
  degradedSources: number;
  staleSources: number;
  unavailableSources: number;
  /** incomplete is true when knowledge is anything less than fully complete, so a
   *  caller can gate "all clear" on it without re-checking every counter. A
   *  fully-understood empty snapshot (`empty`) is COMPLETE knowledge, so it is NOT
   *  incomplete. */
  incomplete: boolean;
  /** countsBounded is true when the three counters above were read off a source list
   *  the backend had already CUT, so each is a floor and not a total. Callers that
   *  print the numbers must say so. */
  countsBounded: boolean;
}

/** A minimal structural view of a product meta envelope (ProductMeta). */
interface MetaLike {
  completeness?: string;
  /** A bounded PREVIEW of the sources, capped by the backend at MaxMetaSources and
   *  ordered least-healthy-first. Never a population to count. */
  sources?: Array<{ status?: string; advisory?: boolean } | null> | null;
  sourcesTruncated?: boolean;
  /** The tally over EVERY source in the snapshot (ProductMeta.SourceCounts), which is
   *  what the counters here are for. Same type the Data sources tally reads, so the
   *  caveat and the tally cannot drift apart. */
  sourceCounts?: SourceCounts | null;
}

/**
 * snapshotKnowledge derives a snapshot's knowledge quality from its product meta:
 * the declared completeness AND the per-source health. A source that is partial,
 * stale or unavailable makes knowledge incomplete even if `completeness` says
 * otherwise, so the strictest signal wins. A missing meta is `unknown` (we cannot
 * assert completeness we never received) and therefore incomplete.
 *
 * The health counters come from `sourceCounts`, the backend's tally over the whole
 * source population -- NOT from `sources`, which is a preview the backend caps at
 * MaxMetaSources after sorting the least healthy to the front. Counting the preview
 * is right until a single health bucket outgrows the cap, and then it silently
 * becomes a count of the worst 50 wearing the words "data sources are unavailable".
 * On a fleet of 61 sources with 60 down, the Data sources tally reads 60 and the
 * caveat directly above it used to read 50.
 *
 * `sources` is still counted when no tally arrives, because an uncut preview IS the
 * population -- but if that preview was cut, the result is marked bounded so the
 * wording can stop claiming a total it does not have.
 */
export function snapshotKnowledge(meta: MetaLike | null | undefined): SnapshotKnowledge {
  if (!meta) {
    return { level: 'unknown', degradedSources: 0, staleSources: 0, unavailableSources: 0, incomplete: true, countsBounded: false };
  }
  let degraded = 0, stale = 0, unavailable = 0, countsBounded = false;
  if (meta.sourceCounts) {
    ({ partial: degraded = 0, stale = 0, unavailable = 0 } = meta.sourceCounts);
  } else {
    // An advisory source never counts against the answer, as in sourceCounts.
    for (const s of meta.sources ?? []) {
      if (s?.advisory) continue;
      switch (s?.status) {
        case 'partial': degraded++; break;
        case 'stale': stale++; break;
        case 'unavailable': unavailable++; break;
      }
    }
    countsBounded = meta.sourcesTruncated === true;
  }
  // Strictest-first: an unavailable source is the worst, then stale, then partial.
  // A degraded source ALWAYS wins over the declared completeness (so a source that
  // is down is never masked by a snapshot that happens to say `empty`/`complete`).
  // Fall back to the declared completeness when no source is individually degraded:
  // `empty` (all sources healthy, no records) is a distinct, COMPLETE-knowledge
  // level, never `unknown`; a missing/unrecognized completeness is `unknown`.
  let level: CompletenessLevel;
  if (unavailable > 0) level = 'unavailable';
  else if (stale > 0) level = 'stale';
  else if (degraded > 0) level = 'partial';
  else if (meta.completeness === 'partial') level = 'partial';
  else if (meta.completeness === 'complete') level = 'complete';
  else if (meta.completeness === 'empty') level = 'empty';
  else level = 'unknown';
  return {
    level, degradedSources: degraded, staleSources: stale, unavailableSources: unavailable,
    incomplete: level !== 'complete' && level !== 'empty', countsBounded,
  };
}

/**
 * degradedSourceSummary names WHICH sources are degraded and how many, as one
 * clause a caveat sentence can be built around.
 *
 * It exists because the level label alone is scope-free. "Source unavailable"
 * printed at the top of the page for a data source that is Available reads as a
 * statement about THAT source, and no reader should have to know that the caveat
 * is talking about the snapshot rather than the thing they navigated to. A count
 * cannot be misread that way: "1 data source is unavailable" beside a source
 * badged Available is plainly about somewhere else.
 *
 * Empty when no individual source is degraded — the snapshot is incomplete for a
 * reason the source list does not explain (a declared-partial completeness, or a
 * meta we never received), and the caller says so instead.
 *
 * When the counts are bounded (an old backend that sent a CUT source list and no
 * tally) the sentence is prefixed with "at least", because the honest thing to do
 * with a floor is to present it as one.
 */
export function degradedSourceSummary(k: SnapshotKnowledge): string {
  const clauses: string[] = [];
  for (const [n, word] of [
    [k.unavailableSources, 'unavailable'],
    [k.staleSources, 'stale'],
    [k.degradedSources, 'partial'],
  ] as Array<[number, string]>) {
    if (n <= 0) continue;
    const verb = n === 1 ? 'is' : 'are';
    // The noun is stated ONCE, on the first clause, so a two-part caveat reads as a
    // sentence rather than as a table: "2 data sources are stale and 1 is partial".
    const subject = clauses.length === 0 ? `${n} data source${n === 1 ? '' : 's'}` : `${n}`;
    clauses.push(`${subject} ${verb} ${word}`);
  }
  if (clauses.length === 0) return '';
  // No serial comma: the last two clauses join with "and".
  const sentence = clauses.length === 1
    ? clauses[0]
    : `${clauses.slice(0, -1).join(', ')} and ${clauses[clauses.length - 1]}`;
  return k.countsBounded ? `at least ${sentence}` : sentence;
}

/** The namespaces a namespace-scoped fleet watches, and the ones it could not read. */
interface WatchedScope {
  /** How many namespaces are watched, including any the reader may not see. */
  count: number;
  /** The watched namespaces the reader may see, sorted. */
  names: string[];
  /** Namespaces a source was told to watch but could not read. */
  unreadable: string[];
}

interface ScopedSourceLike { id?: string; status?: string; kind?: string; namespaces?: string[] | null; namespacesTotal?: number }
interface LimitationLike { code?: string; source?: string; message?: string }

/** The namespace a K8S_NAMESPACE_UNREADABLE limitation names, or ''.
 *  ponytail: read back from the backend's prose ("could not read namespace <ns>: ..."). */
function unreadableNamespace(l: LimitationLike | null | undefined): string {
  if (l?.code !== 'K8S_NAMESPACE_UNREADABLE') return '';
  return /could not read namespace ([^:]+):/.exec(l.message ?? '')?.[1] ?? '';
}

/**
 * watchedScope reads which namespaces the Kubernetes sources watch. Empty when no
 * source reads a namespace list (a cluster-wide source watches every namespace).
 * `count` uses namespacesTotal when set, because the backend caps the names and
 * drops the ones the reader may not read.
 */
export function watchedScope(
  sources: Array<ScopedSourceLike | null> | null | undefined,
  limitations: Array<LimitationLike | null> | null | undefined = [],
): WatchedScope {
  const names = new Set<string>();
  let count = 0;
  for (const s of sources ?? []) {
    if (s?.kind !== 'kubernetes') continue;
    for (const ns of s.namespaces ?? []) names.add(ns);
    count += s.namespacesTotal || (s.namespaces?.length ?? 0);
  }
  const unreadable = new Set((limitations ?? []).map(unreadableNamespace).filter(Boolean));
  return { count, names: [...names].sort(), unreadable: [...unreadable].sort() };
}

/** scopeLabels lists the names to print for `count` namespaces: past 4 the first 3
 *  and "N more", and "N more" for any the backend capped or hid. No name at all with
 *  a count means the backend hid every one from this reader: "none you may read".
 *  ponytail: a tail of capped and hidden names reads "N more"; the meta does not
 *  say which is which. */
export function scopeLabels(names: string[], count: number): string[] {
  if (!names.length && count > 0) return ['none you may read'];
  const more = Math.max(count, names.length) - names.length;
  if (names.length + (more > 0 ? 1 : 0) > 4) return [...names.slice(0, 3), `${Math.max(count, names.length) - 3} more`];
  return more > 0 ? [...names, `${more} more`] : names;
}

/** hiddenScope says `count` watched namespaces are hidden from this reader, the
 *  backend's own wording ("3 namespaces you may not read"). */
export function hiddenScope(count: number): string {
  return `${count} ${count === 1 ? 'namespace' : 'namespaces'} you may not read`;
}

/**
 * classifyError maps a caught error to the honest failure kind. A 404 is a real
 * not-found; a schema/contract violation is a distinct incompatibility the user must
 * see (reload/upgrade); anything else transport-level is backend-unavailable.
 */
export type ErrorKind = 'not-found' | 'schema-error' | 'backend-error';
export function classifyError(err: unknown): ErrorKind {
  if (err instanceof SchemaCompatibilityError || err instanceof ApiContractError) return 'schema-error';
  if (err instanceof ApiError && err.status === 404) return 'not-found';
  return 'backend-error';
}

/**
 * ViewState is the reusable UI state a list/detail view renders. Every empty screen
 * is disambiguated: a genuinely empty fleet, a filter that matched nothing, and
 * "nothing known under incomplete knowledge" are three different truths.
 */
export type ViewState =
  | { kind: 'loading' }
  | { kind: 'backend-error'; message: string }
  | { kind: 'schema-error'; message: string }
  | { kind: 'not-found'; message: string }
  // An empty answer a refresh failed over keeps its state and carries `refreshError`.
  | { kind: 'empty-fleet'; refreshError?: unknown }        // no items, knowledge complete/empty -> genuinely empty
  | { kind: 'empty-unknown'; knowledge: SnapshotKnowledge; refreshError?: unknown } // no items, knowledge incomplete
  // A filter/search matched nothing. It carries the snapshot knowledge so a caller
  // can STILL surface an incompleteness caveat: "no records match this filter" and
  // "knowledge is incomplete" are both true and neither may hide the other.
  | { kind: 'filtered-empty'; knowledge: SnapshotKnowledge; refreshError?: unknown }
  // has data (possibly degraded). `revalidating` marks a refresh in flight OVER that
  // data and `refreshError` a refresh that failed over it -- both are reported
  // alongside the data rather than instead of it.
  | { kind: 'ready'; knowledge: SnapshotKnowledge; revalidating?: boolean; refreshError?: unknown };

export interface ViewStateInput {
  loading: boolean;
  error?: unknown;
  itemCount: number;
  /** filtered is true when a search/filter is active, so 0 results is "no matches",
   *  not "empty fleet". */
  filtered?: boolean;
  knowledge?: SnapshotKnowledge;
  /** answered is true when an answer to the current question is on hand, even one with
   *  no items: a poll over it keeps its empty state instead of a skeleton (#600 P36d). */
  answered?: boolean;
}

/** decideViewState is the single list/detail state machine. */
export function decideViewState(input: ViewStateInput): ViewState {
  const knowledge = input.knowledge ?? snapshotKnowledge(null);

  // STALE-WHILE-REVALIDATE, decided once for every view.
  //
  // Every product view is polled: App.loadGlobal() advances refreshTick on a timer and
  // each view re-runs its query against the SAME question. Ranking "a request is in
  // flight" above "we already have the answer" is what made the entity body, the
  // service list and the graph disappear every few seconds -- the content unmounts,
  // the document shortens, and the browser clamps the reader's scroll position toward
  // the top. A failed refresh was worse still: good data became a not-found or
  // backend-error screen.
  //
  // Data on hand outranks a request in flight and outranks that request's failure.
  // The caller is told both facts through `revalidating` / `refreshError` so it can
  // say so honestly without throwing the page away. The caller is responsible for
  // ensuring itemCount describes the CURRENT question -- data for a question the user
  // has navigated away from must not be counted here.
  if (input.itemCount > 0) {
    const out: ViewState = { kind: 'ready', knowledge };
    if (input.loading) out.revalidating = true;
    if (input.error != null) out.refreshError = input.error;
    return out;
  }

  if (input.loading && !input.answered) return { kind: 'loading' };
  if (input.error != null && !input.answered) {
    const msg = input.error instanceof Error ? input.error.message : String(input.error);
    switch (classifyError(input.error)) {
      case 'not-found': return { kind: 'not-found', message: msg };
      case 'schema-error': return { kind: 'schema-error', message: msg };
      default: return { kind: 'backend-error', message: msg };
    }
  }
  // Nothing on hand, nothing in flight, no failure: the emptiness itself is the answer.
  // A filter matched nothing: distinct from an empty fleet, and it still carries the
  // knowledge so an incompleteness caveat is not hidden by the filtered-empty state.
  const failed = input.error != null ? { refreshError: input.error } : {};
  if (input.filtered) return { kind: 'filtered-empty', knowledge, ...failed };
  // The non-negotiable rule: no items under INCOMPLETE knowledge is not "empty",
  // it is "nothing known that we can see" -- never an all-clear. A fully-understood
  // empty snapshot (complete/empty knowledge) is a genuine empty-fleet.
  if (knowledge.incomplete) return { kind: 'empty-unknown', knowledge, ...failed };
  return { kind: 'empty-fleet', ...failed };
}

/**
 * allClearAllowed gates any blanket "all clear / everything healthy" affordance on
 * COMPLETE knowledge with zero attention. Under partial/stale/unavailable/unknown
 * knowledge it returns false, so the caller shows "no attention items known" with a
 * visible incompleteness caveat instead of asserting health. An operational health
 * tally with any failing or unknown target withholds it too.
 */
export function allClearAllowed(knowledge: SnapshotKnowledge, attentionCount: number, health?: { unavailable?: number; unknown?: number } | null): boolean {
  // A failing health check is a problem and an unknown one a gap in what Pacto sees:
  // either withholds the claim, whatever the attention count says.
  return !knowledge.incomplete && attentionCount <= 0 && !(health?.unavailable || health?.unknown);
}
