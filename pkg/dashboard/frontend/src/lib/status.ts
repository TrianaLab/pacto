/**
 * The one place a status maps to its glyph, word and tone (#600 Decision 2, D7). Every
 * page reads an entity's state from the server's `entityStatus` (five parts and the
 * worst part's reason) and draws it through these helpers; no view derives a status of
 * its own. Unknown is never ok: a part the server could not judge stays unknown here.
 */
import type { components } from './generated/schema';

export type EntityStatus = components['schemas']['Fleet.EntityStatus'];
export type StatusPart = components['schemas']['Fleet.StatusPart'];
export type PartState = StatusPart['state'];
export type PartName = StatusPart['name'];

/** The glyph of a state: colour is never alone, the glyph and the word carry it. */
export const STATE_GLYPH: Record<PartState, string> = { ok: '✓', warn: '▲', err: '✕', unknown: '?' };

/** The word of a state. */
export const STATE_WORD: Record<PartState, string> = { ok: 'OK', warn: 'Warning', err: 'Error', unknown: 'Unknown' };

/** The five parts in strip order, each named by the question it answers. */
export const PART_WORD: Record<PartName, string> = {
  contract: 'Contract valid',
  runtime: 'Runtime conforms',
  dependencies: 'Dependencies fit',
  health: 'Health',
  readiness: 'Ready for production',
};
export const PART_ORDER: PartName[] = ['contract', 'runtime', 'dependencies', 'health', 'readiness'];

/** The section of an entity page each part links to when it carries no drill. */
const PART_SECTION: Record<PartName, string> = {
  contract: 'validation',
  runtime: 'runtime',
  dependencies: 'dependencies',
  health: 'health',
  readiness: 'readiness',
};

/** Any state string as a known state; anything else reads unknown, never ok. */
export function partState(s: string | undefined | null): PartState {
  return s === 'ok' || s === 'warn' || s === 'err' ? s : 'unknown';
}

export interface StatusCell {
  name: PartName;
  label: string;
  state: PartState;
  glyph: string;
  word: string;
  reason: string;
  /** The page section or drill the cell opens. */
  href: string;
  worst: boolean;
}

/**
 * statusCells lays out the five cells of a strip. A part the answer leaves out is
 * unknown with "Not reported", so a strip always shows five cells.
 */
export function statusCells(es: EntityStatus | null | undefined, drillHref: (p: StatusPart) => string = () => ''): StatusCell[] {
  const parts = es?.parts ?? [];
  const worst = es && parts.length ? parts[es.worst]?.name : undefined;
  return PART_ORDER.map((name) => {
    const p = parts.find((x) => x.name === name);
    const state = partState(p?.state);
    return {
      name,
      label: PART_WORD[name],
      state,
      glyph: STATE_GLYPH[state],
      word: STATE_WORD[state],
      reason: p?.reason || 'Not reported',
      href: (p && drillHref(p)) || `#${PART_SECTION[name]}`,
      worst: name === worst && state !== 'ok',
    };
  });
}

/** statusHeadline is "<worst part>: <reason>", or '' when every part is ok. */
export function statusHeadline(es: EntityStatus | null | undefined): string {
  const p = es?.parts?.[es.worst];
  if (!p || partState(p.state) === 'ok') return '';
  return `${PART_WORD[p.name]}: ${es!.reason || p.reason}`;
}

/** worstState is the state a header badge shows for the entity: its worst part's. */
export function worstState(es: EntityStatus | null | undefined): PartState {
  const p = es?.parts?.[es.worst];
  return p ? partState(p.state) : 'unknown';
}

/**
 * headerAndBodyAgree checks that a page's header state and its strip tell one truth:
 * the header shows the worst part's state. Page tests call it with what they render.
 */
export function headerAndBodyAgree(es: EntityStatus | null | undefined, headerState: string): boolean {
  return partState(headerState) === worstState(es);
}

/**
 * complianceState is a target's runtime part from its compliance word, the same rule
 * the server's status model applies to one target (Compliant ok, Warning warn,
 * NonCompliant or Invalid err); anything else, Unknown and NotEvaluated included, is
 * unknown, never ok. List reads carry only the word, so pages that aggregate targets
 * read it here instead of judging it themselves.
 */
export function complianceState(s: string | undefined | null): PartState {
  if (s === 'Compliant') return 'ok';
  if (s === 'Warning') return 'warn';
  if (s === 'NonCompliant' || s === 'Invalid') return 'err';
  return 'unknown';
}
