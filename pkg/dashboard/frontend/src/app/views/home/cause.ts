// The cause of one finding, as the drill explains it on open (#600 M15o): the cause in words, its evidence, the next
// step and the action that fixes it. Every attention category maps to one finding family; the family decides which
// evidence is drawn. Pure: the drill reads the attention item and the service's neighbourhood, nothing else, and the
// code stays secondary text. Nothing here invents a version or a range: what the server does not say stays unsaid.
import type { FocusNode, FocusSpec } from '../../kit/Focus.svelte';
import type { ProductAttentionList, ProductNeighborhood } from '../../../lib/api.ts';
import { FAMILY, FAMILY_TITLE, svcOf, type Family } from '../../data/api/findings.ts';

export type AttItem = NonNullable<ProductAttentionList['items']>[number];
export { FAMILY, FAMILY_TITLE, type Family };
type Edge = NonNullable<ProductNeighborhood['edges']>[number];
export type Cause = { family: Family; title: string; sentence: string; code: string; next: string; cli: string; verb: string; facts: [string, string][]; evidence: FocusSpec | null; provider: string };

// the successor a provider's lifecycle names, as a reader says it: oci://…/postgresql:17.0.0 is "postgresql 17.0.0"
export const refName = (ref: string) => { const last = ref.replace(/^oci:\/\//, '').split('/').pop() || ref; const i = last.search(/[:@]/); if (i < 0) return last; const v = last.slice(i + 1); return `${last.slice(0, i)} ${v.startsWith('sha256:') ? v.slice(0, 19) : v}`; };
// the provider a dependency finding names: the edge from the service to the one its label or reason names
function providerEdge(it: AttItem, edges: Edge[]): Edge | undefined {
  const s = svcOf(it), text = `${it.label} ${it.reason}`;
  const out = edges.filter((e) => e.from?.label === s && e.relation === 'dependency' && e.to?.label && e.to.label !== s);
  return out.filter((e) => text.includes(e.to.label)).sort((a, b) => b.to.label.length - a.to.label.length)[0];
}
const SAY_RANGE: Record<string, string> = { satisfied: 'fits', unsatisfied: 'does not fit', unknown: 'fit unknown' };

// the evidence a dependency family draws: the service, the range it accepts, the provider and the version that range
// leaves out, each a node with its version
function depEvidence(it: AttItem, e: Edge | undefined): FocusSpec | null {
  if (!e) return null;
  const s = svcOf(it), p = e.to.label, claim = e.declaredClaims?.items?.find((c) => c.compatibility) ?? e.declaredClaims?.items?.[0];
  const range = claim?.compatibility || '';
  const consumer: FocusNode = { label: s, sub: range ? undefined : 'declares no range', tone: 'none', edge: { label: range ? `accepts ${range}` : it.category === 'undeclared' ? 'calls, undeclared' : 'uses', style: it.category === 'undeclared' ? 'dash' : undefined } };
  const l = e.providerLifecycle;
  if (it.category === 'lifecycle' && l) {
    const succ = l.successor ? refName(l.successor) : '';
    const excluded = it.code === 'SUCCESSOR_OUT_OF_RANGE';
    return { lt: 'Consumer', rt: succ ? 'Successor' : '', center: { label: `${p}${e.to.version ? ' ' + e.to.version : ''}`, sub: l.sunset ? `sunset ${l.sunset}` : `deprecated ${l.deprecated}`, tone: excluded ? 'warn' : it.severity === 'error' ? 'err' : 'warn' }, left: [consumer],
      right: succ ? [{ label: succ, sub: excluded ? `outside ${range || 'its range'}` : 'next version', tone: excluded ? 'err' : 'none', edge: { label: excluded ? 'excluded' : 'successor', tone: excluded ? 'err' : undefined } }] : [] };
  }
  const st = claim?.rangeStatus;
  return { lt: 'Consumer', rt: '', center: { label: `${p}${e.to.version ? ' ' + e.to.version : ''}`, sub: it.category === 'undeclared' ? 'observed, not declared' : st ? `range ${SAY_RANGE[st] ?? st}` : 'provider', tone: it.severity === 'error' ? 'err' : 'warn' }, left: [consumer], right: [] };
}

// causeOf: the cause of one finding in words, the code as secondary text, the facts that back it and the evidence drawn
export function causeOf(it: AttItem, edges: Edge[] = []): Cause {
  const family = FAMILY[it.category] ?? 'knowledge';
  const e = family === 'lifecycle' || family === 'range' ? providerEdge(it, edges) : undefined;
  const facts: [string, string][] = [];
  if (it.check) facts.push(['Check', it.check]);
  if (it.entity?.environment) facts.push(['Where', it.entity.environment]);
  if (it.caller?.label) facts.push(['Caller', it.caller.label]);
  const l = e?.providerLifecycle;
  if (l) facts.push(['Deprecated since', l.deprecated], ...(l.sunset ? [['Sunset', l.sunset] as [string, string]] : []));
  facts.push(['Seen by', it.source || 'not stated']);
  return {
    family, title: FAMILY_TITLE[family], sentence: sentenceOf(it.reason || it.summary || it.label), code: it.code || '',
    next: it.nextStep || '', cli: it.nextAction?.cli || '', verb: it.nextAction?.verb || '', facts, evidence: depEvidence(it, e), provider: e?.to.label ?? '',
  };
}
// a reason reads as a sentence: capitalised, with a full stop
export const sentenceOf = (s: string) => { const t = s.trim(); return t ? t[0].toUpperCase() + t.slice(1) + (/[.!?]$/.test(t) ? '' : '.') : ''; };
// worst first, so the cause the drill opens on is the one that matters most
const RANK: Record<string, number> = { error: 0, warning: 1, info: 2 };
export const worstFirst = (a: AttItem[]) => a.slice().sort((x, y) => (RANK[x.severity] ?? 3) - (RANK[y.severity] ?? 3));
