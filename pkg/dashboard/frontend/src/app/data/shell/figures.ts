// The shell views' counts (unified audit round 7, lane shell; R6-04 RC12): a count a Home, map or entity view shows of the
// rows it draws comes from here with the rows it heads (countOf, countWhere, sumOf, listSaid: the one counting rule the ax
// views read too), so no shell view counts model rows itself (facts.arch.test.ts 'count'). A count that is a domain fact
// (expiring exceptions, a team's services) has its own named selector below.
export { countOf, countWhere, sumOf, listSaid } from '../ax/figures.ts';
// the state words a shell view draws as a tone, each from the one map of its state (facts.arch.test.ts 'derive')
// scanTone: a vulnerability scan that answered is fine; any other state (too old, failed) warns
export const scanTone = (status?: string): 'ok' | 'warn' => (status === 'scanned' ? 'ok' : 'warn');
// seenTone: a data source that answered observed it; any other reads as inferred
export const seenTone = (status?: string): 'ok' | 'inferred' => (status === 'available' ? 'ok' : 'inferred');
// sourceTone: a data source's state as a tone (available, partial, anything else unknown)
export const sourceTone = (status?: string): 'ok' | 'warn' | 'unknown' => (status === 'available' ? 'ok' : status === 'partial' ? 'warn' : 'unknown');
