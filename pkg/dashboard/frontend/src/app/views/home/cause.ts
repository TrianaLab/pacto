// The cause of one finding, as the drill explains it on open (#600 M15o): the cause in words, its evidence, the next
// step and the action that fixes it. Every attention category maps to one finding family; the family decides which
// evidence is drawn. Pure: the drill reads the attention item and the service's neighbourhood, nothing else, and the
// code stays secondary text. Nothing here invents a version or a range: what the server does not say stays unsaid.
import { builderHref } from '../../kit/doors.ts';
import type { FocusNode, FocusSpec } from '../../kit/Focus.svelte';
import type { ProductAttentionList, ProductNeighborhood } from '../../data/shell/types.ts';
import { familyOf, CATEGORIES, FAMILY_TITLE, svcOf, type Family } from '../../data/shell/home.ts';
import { plural } from '../../kit/kit.ts';
import { toneOf, wordOf } from '../../data/states.ts';
// a finding's tone is its severity's, the server's (pkg/facts States severity.rank, RC06): info is no warning
const sevTone = (sev: string) => toneOf('severity.rank', sev);
import { human } from '../../kit/human.ts';
import { nextStepOf } from '../../data/fix.ts';

export type AttItem = NonNullable<ProductAttentionList['items']>[number];
export { familyOf, CATEGORIES, FAMILY_TITLE, type Family };
type Edge = NonNullable<ProductNeighborhood['edges']>[number];
export type Cause = { family: Family; title: string; sentence: string; code: string; next: string; fixTo: string; cli: string; verb: string; facts: [string, string][]; evidence: FocusSpec | null; provider: string };

// the successor a provider's lifecycle names, as a reader says it: oci://…/postgresql:17.0.0 is "postgresql 17.0.0"
export const refName = (ref: string) => { const last = ref.replace(/^oci:\/\//, '').split('/').pop() || ref; const i = last.search(/[:@]/); if (i < 0) return last; const v = last.slice(i + 1); return `${last.slice(0, i)} ${v.startsWith('sha256:') ? v.slice(0, 19) : v}`; };
// the provider a dependency finding names: the edge from the service to the provider the item names by key (the key the
// fleet graph uses, so an inferred provider's undeclared call finds its edge), else by the name its label or reason says
function providerEdge(it: AttItem, edges: Edge[]): Edge | undefined {
  const s = svcOf(it), pk = it.provider?.key;
  const out = edges.filter((e) => e.from?.label === s && e.to?.label && e.to.label !== s);
  if (pk) { const hit = out.find((e) => e.from?.label === s && e.to.key === pk); if (hit) return hit; }
  const text = `${it.label} ${it.reason}`;
  return out.filter((e) => e.from?.label === s && e.relation === 'dependency' && text.includes(e.to.label)).sort((a, b) => b.to.label.length - a.to.label.length)[0];
}
const MAX_VERSIONS = 4;

// the evidence a dependency family draws from the item's own fields (provider, accepts, providerVersions, successor):
// the service, the range it accepts, the provider and each version the range leaves out, each a node with its version.
// The neighbourhood edge only adds the lifecycle dates and a range the item does not carry.
function depEvidence(it: AttItem, e: Edge | undefined): FocusSpec | null {
  const p = it.provider?.label || e?.to.label;
  if (!p) return null;
  const s = svcOf(it), claim = e?.declaredClaims?.items?.find((c) => c.compatibility) ?? e?.declaredClaims?.items?.[0];
  const range = it.accepts || claim?.compatibility || '', vs = it.providerVersions ?? [];
  const undecl = it.category === 'undeclared', inferred = !!it.provider?.declaration && it.provider.declaration !== 'declared';
  const consumer: FocusNode = { label: s, sub: range || undecl ? undefined : 'declares no range', tone: 'none', edge: { label: range ? `accepts ${range}` : undecl ? 'calls, undeclared' : 'uses', style: undecl ? 'dash' : undefined } };
  const l = e?.providerLifecycle;
  if (it.category === 'lifecycle') {
    const succ = it.successor ? `${p} ${it.successor}` : l?.successor ? refName(l.successor) : '';
    const excluded = it.code === 'SUCCESSOR_OUT_OF_RANGE', ver = vs[0] || e?.to.version || '';
    return { lt: 'Consumer', rt: succ ? 'Successor' : '', center: { label: `${p}${ver ? ' ' + ver : ''}`, sub: l?.sunset ? `sunset ${l.sunset}` : l?.deprecated ? `deprecated ${l.deprecated}` : 'deprecated', tone: excluded ? 'warn' : sevTone(it.severity) }, left: [consumer],
      right: succ ? [{ label: succ, sub: excluded ? `outside ${range || 'its range'}` : 'next version', tone: excluded ? 'err' : 'none', edge: { label: excluded ? 'excluded' : 'successor', tone: excluded ? 'err' : undefined } }] : [] };
  }
  if (it.category === 'out-of-range' && vs.length) {
    const right: FocusNode[] = vs.slice(0, MAX_VERSIONS).map((v) => ({ label: `${p} ${v}`, sub: `outside ${range || 'its range'}`, tone: 'err', edge: { label: 'held', tone: 'err' } }));
    if (vs.length > MAX_VERSIONS) right.push({ label: `${vs.length - MAX_VERSIONS} more versions`, sub: 'all outside the range', tone: 'none', more: true });
    return { lt: 'Consumer', rt: 'Versions the fleet holds', center: { label: p, sub: 'range does not fit', tone: sevTone(it.severity) }, left: [consumer], right };
  }
  const st = claim?.rangeStatus;
  return { lt: 'Consumer', rt: '', center: { label: `${p}${e?.to.version ? ' ' + e.to.version : ''}`, sub: undecl ? (inferred ? 'inferred, observed calls' : 'observed, not declared') : st ? `range ${wordOf('claim.rangeStatus', st, st)}` : 'provider', tone: inferred ? 'inferred' : sevTone(it.severity) }, left: [consumer], right: [] };
}

// the evidence of an open advisory: the running revision that carries it, the package and version it is in, and the
// version that fixes it (or that none is published, which is unknown, never fine)
function advisoryEvidence(it: AttItem): FocusSpec | null {
  const a = it.advisory;
  if (!a) return null;
  return { lt: 'Runs', rt: a.fixedIn ? 'Fix' : '', center: { label: `${a.package}${a.version ? ' ' + a.version : ''}`, sub: `${a.id}, ${a.severity}`, tone: sevTone(it.severity) },
    left: [{ label: `${svcOf(it)} ${a.revision}`, sub: 'running revision', tone: 'none', edge: { label: 'carries' } }],
    right: [a.fixedIn ? { label: `${a.package} ${a.fixedIn}`, sub: 'fixes it', tone: 'ok', edge: { label: 'fixed in' } } : { label: 'no fixed version', sub: 'none is published yet', tone: 'unknown', edge: { label: 'no fix', style: 'dash' } }] };
}
const vexSum = (v: { notAffected: number; underInvestigation: number; affected: number; fixed: number }) => v.notAffected + v.underInvestigation + v.affected + v.fixed;

// causeOf: the cause of one finding in words, the code as secondary text, the facts that back it and the evidence drawn
export function causeOf(it: AttItem, edges: Edge[] = []): Cause {
  const family = familyOf(it.category);
  const e = family === 'lifecycle' || family === 'range' ? providerEdge(it, edges) : undefined;
  const facts: [string, string][] = [];
  if (it.check) facts.push(['Check', it.check]);
  if (it.entity?.environment) facts.push(['Where', it.entity.environment]);
  if (it.caller?.label) facts.push(['Caller', it.caller.label]);
  const l = e?.providerLifecycle;
  if (l) facts.push(['Deprecated since', l.deprecated], ...(l.sunset ? [['Sunset', l.sunset] as [string, string]] : []));
  const a = it.advisory;
  if (a) facts.push(['Advisory', `${a.id}, ${a.severity}${a.open > 1 ? `, the worst of ${a.open} open` : ''}`], ['Package', `${a.package}${a.version ? ' ' + a.version : ''}`], ['Fixed in', a.fixedIn || 'no fixed version is published'], ['Revision', a.revision],
    ['In force on the revision', `${plural(a.exceptions, 'exception')} and ${plural(vexSum(a.vex), 'VEX statement')}, none of them for ${a.id}`]);
  facts.push(['Seen by', it.source || 'not stated']);
  const names = [svcOf(it), it.provider?.label, it.entity?.label, it.caller?.label].filter((x): x is string => !!x);
  // the reason and next step are the finding catalog's sentence and fix (pkg/finding words.go), which the CLI and MCP read too;
  // a contract edit opens the service builder
  const svc = svcOf(it);
  return {
    family, title: FAMILY_TITLE[family], sentence: sentenceOf(said(it.reason || it.summary || it.label || it.code || ''), names), code: it.code || '',
    next: personStep(it.nextStep || ''), fixTo: it.nextAction?.verb === 'edit-contract' && svc ? nextStepOf(it).href : '', cli: it.nextAction?.cli || '', verb: it.nextAction?.verb || '', facts, evidence: a ? advisoryEvidence(it) : depEvidence(it, e), provider: it.provider?.label || e?.to.label || '',
  };
}
// said (R13-16, RC21): a cause never reads as a bare code: a reason that is only a code (INTERFACE_ABSENT) reads as the
// catalog's words for it (kit/human); a reason in words is kept as the server wrote it
const said = (s: string) => (/^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$/.test(s.trim()) ? human(s.trim()) : s);
// a next step as a person reads it on a page (round 3 W13): the CLI run it ends on is what Ask an agent carries, so the
// sentence stops before it ('Add evidence for the runbook check …' and never '… and run pacto ci')
// R8-12: a step with a placeholder to fill in (<team>) or a bare command is no person's step: '' so the drill names the
// control that takes it (data/fix.ts nextStepOf) instead
export const personStep = (s: string) => { const t = s.replace(/,?\s+(?:and|then)\s+run\s+`?pacto\b[^.`]*`?(?=\.|$)/i, '').trim(); return /<[a-z][\w-]*>|^`?pacto\s/i.test(t) ? '' : t; };
// the editor a contract fix opens lives with the one next-step rule (data/fix.ts)
export { fixHref } from '../../data/fix.ts';
// a reason reads as a sentence: capitalised, with a full stop; a sentence that opens on a name (billing-cycles accepts …)
// keeps the name's case
export const sentenceOf = (s: string, names: string[] = []) => {
  const t = s.trim();
  if (!t) return '';
  const keep = names.some((n) => t.startsWith(n) && !/[A-Za-z0-9]/.test(t[n.length] ?? ' '));
  return (keep ? t : t[0].toUpperCase() + t.slice(1)) + (/[.!?]$/.test(t) ? '' : '.');
};
// worst first, so the cause the drill opens on is the one that matters most (one rule with the drill's finding set)
export { worstFirst } from '../../data/shell/drill.ts';
// the same finding on more than one resource (two resources a workload does not read) is one row, its first (cold test 3,
// C9): a dedupe, never a count (the drill's figures are served)
export function distinctFindings<T extends { summary?: string; label?: string }>(items: T[]): { it: T; i: number }[] {
  const seen = new Set<string>();
  return items.flatMap((it, i) => { const k = it.summary || it.label || ''; if (seen.has(k)) return []; seen.add(k); return [{ it, i }]; });
}
// R6-15 (RC63): a line beside the cause says something the cause has not said already. restates: every word of extra
// (lowercased, without the small words) is in base, so a finding box never repeats its title as its subtitle
// ("Readiness is below its minimum" over "Readiness below minimum"); addsNumbers: a wait's reason that names only figures
// the cause already gave ("Readiness 50, minimum 80" under "Readiness scores 50, below its minimum of 80") is left out
const SMALL = new Set(['a', 'an', 'the', 'is', 'its', 'it', 'of', 'to', 'in', 'on', 'and', 'or', 'for', 'be', 'are']);
const words = (s: string) => s.toLowerCase().split(/[^a-z0-9]+/).filter((w) => w && !SMALL.has(w));
export const restates = (base: string, extra: string) => { const b = new Set(words(base)), e = words(extra); return e.length > 0 && e.every((w) => b.has(w)); };
export const addsNumbers = (base: string, extra: string) => { const n = (s: string) => s.match(/\d+(?:\.\d+)?/g) ?? []; const b = new Set(n(base)), e = n(extra); return !e.length || e.some((x) => !b.has(x)); };

// byVerdict (R13-16, RC21): the drill's column of checks or findings in separate labelled groups, Fail, then Warn, then Can't
// tell, then Pass, never one "Failing checks" column that holds a warning and an unknown. Stable inside a group, so each
// row keeps the index its cause opens by. cls: each row's class from the one classification (data/facts.registry drillRows).
// Each group's label is the server's (pkg/facts States tone.verdict, RC06).
const VERDICT_ORDER = ['err', 'warn', 'unknown', 'ok'] as const;
export function byVerdict<T>(rows: readonly T[], cls: (r: T, i: number) => (typeof VERDICT_ORDER)[number]): (T & { grp: string })[] {
  const tagged = rows.map((r, i) => ({ r, c: cls(r, i), i }));
  return VERDICT_ORDER.flatMap((c) => tagged.filter((t) => t.c === c).map((t) => ({ ...t.r, grp: wordOf('tone.verdict', c) })));
}
