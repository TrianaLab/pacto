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

// drillFig (R7-13, R8-12, RC21): the one count a drill shows of what it lists, in the center node, the lede, the cause list
// and the drawing's row labels alike, from one classification per row (rowClass). A runtime drill lists the conformance
// checks the target reports, so it counts them by result ("4 conformance checks: 2 fail, 1 warn, 1 Pacto can't tell") and
// each drawn check is labelled with the same word (Fails, Warns, Can't tell); any other drill counts the rows it draws (one
// per distinct finding, the caller dedupes them) by the one four-state tally, each row labelled Problem, Warning or Can't
// tell. rows[i] is the word the drawing writes on row i, so the text and the drawing cannot disagree.
import { plural } from '../../kit/kit.ts';
import { complianceTally, tallySaid, sevOf, findingTri } from '../verdict.ts';
type Sev = { severity?: string | null; category?: string };
export type RowClass = 'err' | 'warn' | 'unknown' | 'ok';
// a conformance check's result: an error fails, a warning warns, anything else (info, unknown) Pacto cannot tell
export const checkClass = (severity?: string | null): RowClass => (severity === 'error' ? 'err' : severity === 'warning' ? 'warn' : 'unknown');
export const CHECK_WORD: Record<RowClass, string> = { err: 'Fails', warn: 'Warns', unknown: "Can't tell", ok: 'Passes' };
export const FINDING_WORD: Record<RowClass, string> = { err: 'Problem', warn: 'Warning', unknown: "Can't tell", ok: 'OK' };
// a finding's class as the four-state tally counts it (complianceTally): info is OK, else its mark (sevOf)
const findingClass = (it: Sev): RowClass => { const x = it as Parameters<typeof sevOf>[0]; return findingTri(x) === 'OK' ? 'ok' : sevOf(x); };
export function drillFig(items: readonly Sev[], checks: readonly Sev[], runtime: boolean): { n: number; said: string; rows: { cls: RowClass; word: string }[] } {
  if (runtime) {
    const rows = checks.map((c) => { const cls = checkClass(c.severity); return { cls, word: CHECK_WORD[cls] }; });
    const k = (c: RowClass) => rows.filter((r) => r.cls === c).length;
    return { n: rows.length, rows, said: `${plural(rows.length, 'conformance check')}: ${[k('err') ? `${k('err')} fail` : '', k('warn') ? `${k('warn')} warn` : '', k('unknown') ? `${k('unknown')} Pacto can't tell` : ''].filter(Boolean).join(', ')}`.replace(/: $/, '') };
  }
  const rows = items.map((it) => { const cls = findingClass(it); return { cls, word: FINDING_WORD[cls] }; });
  return { n: items.length, rows, said: tallySaid(complianceTally(items as Parameters<typeof complianceTally>[0])) || 'no open finding' };
}
