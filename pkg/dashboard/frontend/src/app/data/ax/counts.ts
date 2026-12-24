// Lane ax's named figures (unified audit round 10, S0, RC12): the counts the target page, the contract page and the
// Changes views show, each computed here once over the rows it heads, so no view calls a raw counting primitive
// (facts.arch.test.ts, rule helper) and a summary and the list it folds are one answer.

type Finding = { code: string; severity: string };
// the rows a predicate keeps and a column's total, over one model's rows (a contract's, a target's): this page's own figures
const nWhere = <T>(rows: readonly T[] | null | undefined, p: (x: T) => unknown) => (rows ?? []).filter(p).length;
const nSum = <T>(rows: readonly T[] | null | undefined, f: (x: T) => number | null | undefined) => (rows ?? []).reduce((a, x) => a + (f(x) ?? 0), 0);
const SEV: Record<string, number> = { error: 3, err: 3, warning: 2, warn: 2, unknown: 1 };

// targetFigs: a running target's findings, grouped by code, their worst severity and its limitations
export function targetFigs(m: { findings: readonly Finding[]; limitations: readonly unknown[] }) {
  const by = new Map<string, number>();
  for (const f of m.findings) by.set(f.code, (by.get(f.code) || 0) + 1);
  const worst = m.findings.reduce((a, f) => ((SEV[f.severity] ?? 0) > (SEV[a] ?? 0) ? f.severity : a), '');
  return { findings: (m.findings?.length ?? 0), byCode: [...by], kinds: by.size, worst, limitations: (m.limitations?.length ?? 0) };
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
export function contractFigs(m: ContractLike, svcDeps: readonly Dep[], provs: readonly string[]) {
  const life = (w: string) => nWhere(m.envs, (e) => e.lifetime === w);
  return {
    sections: (m.completeness?.length ?? 0), declared: nWhere(m.completeness, ([, s]) => s === 'declared'),
    ifaces: (m.ifaces?.length ?? 0), ops: nSum(m.ifaces, (i) => i.ops),
    svcDeps: (svcDeps?.length ?? 0), svcOptional: nWhere(svcDeps, (d) => !d.required),
    deps: (m.deps?.length ?? 0), optional: nWhere(m.deps, (d) => !d.required), unresolved: nWhere(m.deps, (d) => !!d.unresolved),
    inRange: nWhere(m.deps, (d) => d.rangeStatus === 'in-range'), outOfRange: nWhere(m.deps, (d) => d.rangeStatus === 'out-of-range'), rangeUnknown: nWhere(m.deps, (d) => d.rangeStatus === 'unknown'),
    configs: (m.configs?.length ?? 0), keys: (m.keys?.length ?? 0), secrets: nWhere(m.keys, (k) => !!k.secretRef), policies: (m.policies?.length ?? 0),
    propsRequired: nWhere(m.props, (k) => !!k.required), propsSecret: nWhere(m.props, (k) => !!k.secretRef),
    envs: (m.envs?.length ?? 0), persistent: life('persistent'), temporary: life('temporary'), expired: nWhere(m.envs, (e) => !!e.expired),
    checks: (m.checks?.length ?? 0), findings: (m.findings?.length ?? 0), metadata: (m.metadata?.length ?? 0),
    accepted: (m.accepted?.length ?? 0), breaks: m.acceptedBreaks ? (m.acceptedBreaks?.length ?? 0) : null,
    fields: m.fields ? (m.fields?.length ?? 0) : null, byProv: Object.fromEntries(provs.map((k) => [k, nWhere(m.fields, (f) => f.prov === k)])) as Record<string, number>,
  };
}
// rowCount: how many rows a list heads (errors, lines, referrers, licences): the one count a list's heading shows
export const rowCount = (rows: readonly unknown[] | null | undefined) => (rows?.length ?? 0);

// historyFigs: a version history's breaking, held and unknown changes over its bins, and one group's figures
export const historyFigs = (bins: readonly { breaking?: number; held?: number; unknown?: number }[]) => ({ breaking: nSum(bins, (c) => c.breaking), held: nSum(bins, (c) => c.held), unknown: nSum(bins, (c) => c.unknown) });
export const groupFigs = (steps: readonly { class?: string; folded?: number }[]) => ({
  breaking: nWhere(steps, (h) => h.class === 'breaking'), unknown: nWhere(steps, (h) => h.class === 'unknown' || h.class === 'potential'), revisions: nSum(steps, (h) => h.folded || 1),
});
// incompatibleCallers: the direct callers a change breaks, from the impact's buckets when it has them, else from the rows
// when the rows hold every incompatible caller; null when neither answers
export function incompatibleCallers(direct: number, buckets: readonly { key: string; count: number }[] | null | undefined, incs: readonly { direct?: boolean }[], incTotal: number): { inc: number; n: number } | null {
  if (buckets) return { inc: nSum(buckets, (b) => (b.key === 'breaks' || b.key === 'incompatible' ? b.count : 0)), n: direct };
  return (incs?.length ?? 0) === incTotal ? { inc: nWhere(incs, (c) => !!c.direct), n: direct } : null;
}

// persistenceSaid: the contract's declared state section (its persistence, not a status) in words, 'not declared' without one
export const persistenceSaid = (st: { type: string; scope?: string; durability?: string; criticality?: string } | null | undefined): string =>
  !st ? 'not declared' : `${st.type}${st.scope || st.durability ? ` · persistence ${[st.scope, st.durability].filter(Boolean).join(', ')}` : ''}${st.criticality ? ` · data criticality ${st.criticality}` : ''}`;
