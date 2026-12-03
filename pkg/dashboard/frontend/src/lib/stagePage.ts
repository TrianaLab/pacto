/**
 * The Stage page's words (#600 P22): its headline from the status of the targets it
 * places, and the Stages that flow into and out of it from the service's promotion
 * graph (never from name order). Pure, so the page and its tests agree.
 */
import { complianceState, type PartState } from './status.ts';

/** serviceKeyOf is the canonical service key of a delivery service (fleet NewServiceKeyDomain). */
export function serviceKeyOf(domain: string, name: string): string {
  const esc = (s: string) => s.replaceAll('%', '%25').replaceAll('/', '%2F');
  return domain ? `${esc(domain)}/${esc(name)}` : esc(name);
}

export interface PlacedTarget { label?: string; key: string; status?: string; stale?: boolean }

export interface StageHeadlineInput {
  frozen?: boolean;
  frozenReason?: string;
  held: number;
  targets: PlacedTarget[];
  /** Every placed target was listed (the read was complete and not cut short). */
  complete: boolean;
  version: string;
}

/**
 * stageHeadline is the Stage's one sentence. The worst placed target decides it: a
 * Stage with one NonCompliant target never reads verified everywhere, and a Stage
 * whose targets Pacto could not all see says what is unknown.
 */
export function stageHeadline(i: StageHeadlineInput): { state: PartState; text: string } {
  if (i.frozen) return { state: 'warn', text: `Frozen${i.frozenReason ? `: ${i.frozenReason}` : ''}. Nothing promotes until someone unfreezes it.` };
  if (i.held) return { state: 'warn', text: `${i.held === 1 ? '1 change is' : `${i.held} changes are`} held, waiting for a person.` };
  const states = i.targets.map((t) => (t.stale ? 'unknown' : complianceState(t.status)));
  const bad = i.targets.find((_, k) => states[k] === 'err');
  if (bad) return { state: 'err', text: `Not compliant on ${bad.label || bad.key}${states.filter((s) => s === 'err').length > 1 ? ` and ${states.filter((s) => s === 'err').length - 1} more` : ''}.` };
  const warn = i.targets.find((_, k) => states[k] === 'warn');
  if (warn) return { state: 'warn', text: `Warning on ${warn.label || warn.key}.` };
  const unknown = states.filter((s) => s === 'unknown').length;
  if (!i.targets.length) return { state: 'unknown', text: `${i.version ? `Points at ${i.version}; ` : ''}no placed target observed, so where it runs is unknown.` };
  if (unknown || !i.complete) return { state: 'unknown', text: `${unknown ? `${unknown} of ${i.targets.length} placed targets unknown` : 'Not every placed target was listed'}, so compliance everywhere is unknown.` };
  return { state: 'ok', text: `Running ${i.version || 'its version'}, compliant in every placed target.` };
}

/** The Stages a promotion edge names, namespace/name, into and out of one Stage. */
export function flowOf(edges: { from: string; to: string }[] | null | undefined, self: string): { from: string[]; to: string[] } {
  const e = edges ?? [];
  return { from: e.filter((x) => x.to === self).map((x) => x.from), to: e.filter((x) => x.from === self).map((x) => x.to) };
}
