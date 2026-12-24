// Lane ax's named figures (unified audit round 10, S0, RC12): the counts the target page, the contract page and the
// Changes views show, each computed here once over the rows it heads, so no view calls a raw counting primitive
// (facts.arch.test.ts, rule helper) and a summary and the list it folds are one answer.
import { countOf, countWhere, sumOf, sectionFigs, envFigs } from '../count.ts';

type Finding = { code: string; severity: string };
const SEV: Record<string, number> = { error: 3, err: 3, warning: 2, warn: 2, unknown: 1 };

// targetFigs: a running target's findings, grouped by code, their worst severity and its limitations
export function targetFigs(t: { findings: readonly Finding[]; limitations: readonly unknown[] }) {
  const by = new Map<string, number>();
  for (const f of t.findings) by.set(f.code, (by.get(f.code) || 0) + 1);
  const worst = t.findings.reduce((a, f) => ((SEV[f.severity] ?? 0) > (SEV[a] ?? 0) ? f.severity : a), '');
  return { findings: countOf(t.findings), byCode: [...by], kinds: by.size, worst, limitations: countOf(t.limitations) };
}

// contractFigs: a contract revision's section, interface, dependency, configuration, environment and field figures
type Dep = { required?: boolean; unresolved?: unknown; rangeStatus?: string };
type Env = { lifetime?: string; expired?: boolean };
type ContractLike = {
  completeness: readonly (readonly [string, string])[]; ifaces: readonly { ops: number | null }[]; deps: readonly Dep[]; keys: readonly { secretRef?: unknown }[];
  props: readonly { required?: boolean; secretRef?: unknown }[]; configs: readonly unknown[]; policies: readonly unknown[]; envs: readonly Env[];
  checks: readonly unknown[]; findings: readonly unknown[]; metadata: readonly unknown[]; accepted: readonly unknown[];
  acceptedBreaks?: readonly unknown[] | null; fields?: readonly { prov: string }[] | null;
};
export function contractFigs(rev: ContractLike, svcDeps: readonly Dep[], provs: readonly string[]) {
  return {
    ...sectionFigs(rev.completeness),
    ifaces: countOf(rev.ifaces), ops: sumOf(rev.ifaces, (i) => i.ops),
    svcDeps: countOf(svcDeps), svcOptional: countWhere(svcDeps, (d) => !d.required),
    deps: countOf(rev.deps), optional: countWhere(rev.deps, (d) => !d.required), unresolved: countWhere(rev.deps, (d) => !!d.unresolved),
    inRange: countWhere(rev.deps, (d) => d.rangeStatus === 'in-range'), outOfRange: countWhere(rev.deps, (d) => d.rangeStatus === 'out-of-range'), rangeUnknown: countWhere(rev.deps, (d) => d.rangeStatus === 'unknown'),
    configs: countOf(rev.configs), keys: countOf(rev.keys), secrets: countWhere(rev.keys, (k) => !!k.secretRef), policies: countOf(rev.policies),
    propsRequired: countWhere(rev.props, (k) => !!k.required), propsSecret: countWhere(rev.props, (k) => !!k.secretRef),
    envs: countOf(rev.envs), ...envFigs(rev.envs),
    checks: countOf(rev.checks), findings: countOf(rev.findings), metadata: countOf(rev.metadata),
    accepted: countOf(rev.accepted), breaks: rev.acceptedBreaks ? countOf(rev.acceptedBreaks) : null,
    fields: rev.fields ? countOf(rev.fields) : null, byProv: Object.fromEntries(provs.map((k) => [k, countWhere(rev.fields, (f) => f.prov === k)])) as Record<string, number>,
  };
}
// rowCount: how many rows a list heads (errors, lines, referrers, licences): the one count a list's heading shows
export const rowCount: (rows: readonly unknown[] | null | undefined) => number = countOf;

// historyFigs: a version history's breaking, held and unknown changes over its bins, and one group's figures
export const historyFigs = (bins: readonly { breaking?: number; held?: number; unknown?: number }[]) => ({ breaking: sumOf(bins, (c) => c.breaking), held: sumOf(bins, (c) => c.held), unknown: sumOf(bins, (c) => c.unknown) });
export const groupFigs = (steps: readonly { class?: string; folded?: number }[]) => ({
  breaking: countWhere(steps, (h) => h.class === 'breaking'), unknown: countWhere(steps, (h) => h.class === 'unknown' || h.class === 'potential'), revisions: sumOf(steps, (h) => h.folded || 1),
});
// incompatibleCallers: the direct callers a change breaks, from the impact's buckets when it has them, else from the rows
// when the rows hold every incompatible caller; null when neither answers
export function incompatibleCallers(direct: number, buckets: readonly { key: string; count: number }[] | null | undefined, incs: readonly { direct?: boolean }[], incTotal: number): { inc: number; n: number } | null {
  if (buckets) return { inc: sumOf(buckets, (b) => (b.key === 'breaks' || b.key === 'incompatible' ? b.count : 0)), n: direct };
  return countOf(incs) === incTotal ? { inc: countWhere(incs, (c) => !!c.direct), n: direct } : null;
}

// persistenceSaid: the contract's declared state section (its persistence, not a status) in words, 'not declared' without one
export const persistenceSaid = (st: { type: string; scope?: string; durability?: string; criticality?: string } | null | undefined): string =>
  !st ? 'not declared' : `${st.type}${st.scope || st.durability ? ` · persistence ${[st.scope, st.durability].filter(Boolean).join(', ')}` : ''}${st.criticality ? ` · data criticality ${st.criticality}` : ''}`;
