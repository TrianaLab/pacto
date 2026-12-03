/**
 * The service page folds and its variants (#600 P17), as pure functions so the pages
 * and their tests read one answer. The inferred service's evidence figure reads only
 * the service's own detail, so its evidence can never belong to another service; the
 * contributed service's figure is the producer chain of its signed contribution. A
 * value the server leaves out is unknown, never a positive.
 */
import { countOf, statusLabel } from './format.ts';
import { formatDateTime } from './dateFormat.ts';
import { hashForHref } from './router.ts';
import { ownerKeyLabel } from './owners.ts';
import type { FocusSide, FocusNode, Ref } from './serviceCore.ts';

interface From { value?: string; from?: string }
interface Workload {
  kind?: string; name?: string; namespace?: string; cluster?: string; source?: string; observedAt?: string;
  image?: From | null; ports?: { port?: number; from?: string }[] | null; probes?: { kind?: string; from?: string }[] | null;
}
interface Fact { value?: string; source?: string }
export interface InferredLike {
  workload?: Workload | null; callsObserved?: boolean;
  calls?: { total?: number; items?: Ref[] | null } | null;
  ownership?: { inferred?: Fact | null } | null; inferredBusinessDomain?: Fact | null;
}

/**
 * inferredEvidence lays out "What did Pacto see, and what would a contract say?": what
 * Pacto read on the left (the workload, its traffic, a catalog), what a contract would
 * declare on the right, each proposal naming where it came from. A value nobody
 * reported stays unknown on the right.
 */
export function inferredEvidence(s: InferredLike): { left: FocusSide; right: FocusSide; summary: string } {
  const w = s.workload ?? {};
  const src = w.source || 'an unknown source';
  const left: FocusNode[] = [{ label: 'Workload', sub: [w.kind, [w.namespace, w.name].filter(Boolean).join('/'), `read by ${src}`].filter(Boolean).join(' · '), tone: 'ok', edge: { style: 'obs' } }];
  const calls = s.calls?.items ?? [];
  const callTotal = s.calls?.total ?? calls.length;
  if (s.callsObserved || callTotal) left.push({ label: 'Traffic', sub: `calls ${countOf(callTotal, 'declared service')}`, tone: 'ok', edge: { style: 'obs' } });
  const owner = s.ownership?.inferred;
  const domain = s.inferredBusinessDomain;
  if (owner || domain) left.push({ label: 'Catalog', sub: [owner?.source, domain?.source].filter(Boolean).filter((v, i, a) => a.indexOf(v) === i).join(', ') || 'a catalog', tone: 'neutral', edge: { style: 'proj' } });

  const prop = (label: string, value: string | undefined, from: string): FocusNode => (value
    ? { label: `${label}: ${value}`, sub: `proposed · from ${from}`, tone: 'ok', edge: { style: 'obs' } }
    : { label: `${label}: unknown`, sub: 'nothing reported it', tone: 'unknown', edge: { style: 'proj' } });
  // Three a side keep the figure inside its mark budget; the image is in Observed runtime.
  const first = calls[0];
  const right: FocusNode[] = [
    prop('owner', owner?.value ? ownerKeyLabel(owner.value) : undefined, owner?.source || 'a catalog'),
    prop('service.domain', domain?.value, domain?.source || 'a catalog'),
    first
      ? { label: `dependencies: ${first.label || first.key}`, sub: `seen calling it · range unknown${callTotal > 1 ? ` · ${countOf(callTotal - 1, 'more call')}` : ''}`, tone: 'unknown', href: first.href ? hashForHref(first.href) : '', edge: { style: 'proj' } }
      : { label: 'dependencies: unknown', sub: s.callsObserved ? 'no call to a declared service seen' : 'no traffic source reads it', tone: 'unknown', edge: { style: 'proj' } },
  ];
  const proposed = right.filter((n) => n.tone === 'ok').length;
  const summary = `Pacto read ${countOf(left.length, 'source')} and proposes ${countOf(proposed, 'value')}; ${countOf(right.length - proposed, 'value')} ${right.length - proposed === 1 ? 'stays' : 'stay'} unknown. Nothing is part of a contract until a person declares it.`;
  return { left: { title: 'What Pacto saw', nodes: left }, right: { title: 'What a contract would say', nodes: right }, summary };
}

export interface Contribution { producer?: string; cluster?: string; repository?: string; ref?: string; keyId?: string; readAt?: string; asOf?: string; stale?: boolean; newerRefused?: boolean }

/**
 * contributionChain lays out "Who told Pacto about this service?": the producer that
 * reported it, its signed record and when Pacto read it. A stale record or a refused
 * newer one is said in the summary.
 */
export function contributionChain(c: Contribution): { left: FocusSide; right: FocusSide; summary: string } {
  const producer = c.producer || 'an unknown producer';
  const read = formatDateTime(c.readAt || c.asOf);
  const left: FocusSide = { title: 'Told Pacto', nodes: [{ label: producer, sub: [c.cluster && `cluster ${c.cluster}`, c.repository].filter(Boolean).join(' · ') || 'producer', tone: 'neutral', edge: { label: 'signed contribution', style: 'obs' } }] };
  const right: FocusSide = { title: 'Recorded as', nodes: [{ label: c.ref || 'contribution record', sub: [c.keyId && `key ${c.keyId}`, read && `read ${read}`].filter(Boolean).join(' · '), tone: c.stale ? 'warn' : 'neutral', edge: { style: c.stale ? 'stale' : 'obs' } }] };
  const words = [
    `${producer} reports this service as a signed inferred record${read ? `, read ${read}` : ''}.`,
    c.stale ? 'The record is stale.' : '',
    c.newerRefused ? 'Pacto refused a newer record from it.' : '',
    'A declared contract with the same name replaces it; it never clears a gate.',
  ];
  return { left, right, summary: words.filter(Boolean).join(' ') };
}

/** The compatibility group of a dependent: its status in words, unknown when absent. */
export function dependentGroup(r: Ref): string {
  return r.status ? statusLabel(r.status) : 'Unknown';
}
