/**
 * The target page's words and groups (#600 P22): how the declared revision and the
 * observed runtime match, the findings by code and the conformance coverage. Pure, so
 * the page and its tests read the same sentences.
 */
import type { PartState } from './status.ts';

export interface TargetFinding { code?: string; severity?: string; contractPath?: string; message?: string; category?: string }

/** A finding's severity as a state: glyph and word come from lib/status. */
export function severityState(sev: string | undefined): PartState {
  return sev === 'error' ? 'err' : sev === 'warning' ? 'warn' : sev === 'info' ? 'ok' : 'unknown';
}

const RANK: Record<PartState, number> = { err: 0, warn: 1, unknown: 2, ok: 3 };

export interface FindingGroup { code: string; count: number; state: PartState }

/** findingGroups counts the findings per code, worst severity first, then the largest. */
export function findingGroups(items: TargetFinding[]): FindingGroup[] {
  const m = new Map<string, FindingGroup>();
  for (const f of items) {
    const code = f.code || 'UNCODED';
    const g = m.get(code) ?? { code, count: 0, state: 'ok' as PartState };
    g.count++;
    const s = severityState(f.severity);
    if (RANK[s] < RANK[g.state]) g.state = s;
    m.set(code, g);
  }
  return [...m.values()].sort((a, b) => RANK[a.state] - RANK[b.state] || b.count - a.count || a.code.localeCompare(b.code));
}

/** A finding about the image digest contradicts "the running digest is the published one". */
export const isDigestFinding = (f: TargetFinding): boolean => /DIGEST/i.test(f.code ?? '');

/**
 * matchSentence says how the running thing matches its declared revision. It never
 * claims the running digest is the published one while a finding says it differs:
 * the finding is the evidence, so the sentence defers to it.
 */
export function matchSentence(linkState: string | undefined, revision: string, findings: TargetFinding[], digest = ''): string {
  const digestFinding = findings.find(isDigestFinding);
  const differs = digestFinding ? ` The running image digest differs from the published one (${digestFinding.code}).` : '';
  if ((linkState === 'exact' || linkState === 'inferred') && !revision) {
    return `The match is ${linkState}, yet the answer names no revision, so none is shown.${differs}`;
  }
  switch (linkState) {
    case 'exact':
      return digestFinding ? `Revision ${revision} matched exactly by its link.${differs}`
        : `Revision ${revision} matched exactly${digest ? ': the running image digest is the published one' : ''}.`;
    case 'inferred':
      return `Revision ${revision} is inferred, never certain.${differs}`;
    case 'ambiguous':
      return `More than one known revision matches what we observed here, so we cannot say which one is running. Something is running here. The gap is in what Pacto can see.${differs}`;
    default:
      return `Nothing we observed here ties back to a known revision, so we cannot say which one is running. Something is running here. The gap is in what Pacto can see.${differs}`;
  }
}

/** moreWords says what a bounded preview leaves out: "Showing 200 of 250." or, with no total, "Showing 200. More exist; total unknown." */
export function moreWords(p: { count?: number; total?: number | null; truncated?: boolean } | null | undefined): string {
  if (!p?.truncated) return '';
  return p.total != null && p.total > (p.count ?? 0) ? `Showing ${p.count ?? 0} of ${p.total}.` : `Showing ${p.count ?? 0}. More exist; total unknown.`;
}

/** coverageWords is the coverage meter's caption: "5 of 8 checks evaluated". */
export function coverageWords(c: { evaluated?: number; required?: number } | null | undefined): string {
  if (!c || !c.required) return 'No conformance check applies';
  return `${c.evaluated ?? 0} of ${c.required} ${c.required === 1 ? 'check' : 'checks'} evaluated`;
}

/** The checks that could not run, in words; unknown never counts as compliant. */
export function unevaluatedWords(c: { evaluated?: number; required?: number } | null | undefined): string {
  const n = Math.max(0, (c?.required ?? 0) - (c?.evaluated ?? 0));
  return n ? `${n} ${n === 1 ? 'check' : 'checks'} could not run: no source reports them. Unknown never counts as compliant.` : 'Every check ran.';
}
