// The one state rule of a read (R11-11, RC60): which state a list draws is decided by the read, never by the component.
// A read that failed is an error, one still answering is loading, one that came back with rows but not all of them is
// partial, and one with no rows is truly empty only when every filter stands at its default: then the page says why there
// is nothing and offers what makes something (never "no match" with every filter at Everything, R11-11 empty History);
// with a filter set it is a no match, whose action clears the filters. readState.test.ts iterates every combination.
export type ReadState = 'loading' | 'error' | 'empty' | 'nomatch' | 'partial' | 'rows';
export function listState(o: { rows: number | null | undefined; error?: boolean; filtered: boolean; partial?: boolean }): ReadState {
  if (o.error) return 'error';
  if (o.rows == null) return 'loading';
  if (o.rows === 0) return o.filtered ? 'nomatch' : 'empty';
  return o.partial ? 'partial' : 'rows';
}
// filtered: whether any of a page's filter keys holds a value in its address (paging and focus keys are no filters)
export const filtered = (q: URLSearchParams, keys: readonly string[]): boolean => keys.some((k) => !!q.get(k)?.trim());
// the Timeline's filters (kit/TimelineFilters.svelte), the keys History and the Audit log filter by
export const TIMELINE_FILTERS = ['who', 'actor', 'env', 'where', 'range', 'q', 'reg', 'registry', 'sig', 'obj', 'object', 'action', 'act'] as const;
