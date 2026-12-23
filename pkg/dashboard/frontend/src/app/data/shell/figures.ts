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

// drillFig (R7-13, RC21): the one count a drill shows of what it lists, in the center node, the lede and the cause list
// alike. A runtime drill lists the conformance checks the target reports, so it counts them by result ("4 conformance
// checks: 2 fail, 2 warn"), never the attention items behind them (the node said 3 findings beside "4 checks fail"); any
// other drill counts its findings by the one four-state tally.
import { plural } from '../../kit/kit.ts';
import { complianceTally, tallySaid } from '../verdict.ts';
type Sev = { severity?: string | null; category?: string };
export function drillFig(items: readonly Sev[], checks: readonly Sev[], runtime: boolean): { n: number; said: string } {
  if (runtime) {
    const fail = checks.filter((c) => c.severity === 'error').length, warn = checks.filter((c) => c.severity === 'warning').length;
    return { n: checks.length, said: `${plural(checks.length, 'conformance check')}: ${[fail ? `${fail} fail` : '', warn ? `${warn} warn` : '', checks.length - fail - warn ? `${checks.length - fail - warn} other` : ''].filter(Boolean).join(', ')}` };
  }
  return { n: items.length, said: tallySaid(complianceTally(items as Parameters<typeof complianceTally>[0])) || 'no open finding' };
}
