// Words and choices of the adoption surfaces: the Delivery view's Adoption
// block, the service page's Adoption line and the First value card.
import type { AdoptionRow } from './api.ts';

/** The three steps of an adoption, in order, with the words a reader sees. */
export const STEPS = [
  { step: 'observe', label: 'observe' },
  { step: 'gate', label: 'gate' },
  { step: 'oci', label: 'OCIOps' },
] as const;

export function stepLabel(step: string): string {
  return STEPS.find((s) => s.step === step)?.label ?? step;
}

/** The gate verdict glyph and word. An empty verdict is unknown, never clear. */
export function verdictOf(gate: string | undefined): { glyph: string; word: string; tone: string } {
  switch (gate) {
    case 'clear': return { glyph: '✓', word: 'clear', tone: 'ok' };
    case 'blocked': return { glyph: '✕', word: 'blocked', tone: 'err' };
    case 'unverified': return { glyph: '?', word: 'unverified', tone: 'warn' };
    default: return { glyph: '?', word: 'unknown', tone: 'muted' };
  }
}

/** Whether a row belongs in the Adoption block: the OCIOps step, or a revert under way. */
export function inBlock(r: AdoptionRow): boolean {
  return r.step === 'oci' || !!r.operation;
}

/** The plan state of a row: the open switch and what it waits for, or the verdict. */
export function planState(r: AdoptionRow): string {
  if (r.refusal) return `refused: ${r.refusal.code}`;
  if (r.operation) return r.approval ? 'switch waits for a person' : 'switch under way';
  if (r.step === 'oci') return 'switch not planned yet';
  return `gate ${verdictOf(r.gate).word}`;
}

/** The service page line: "Adoption: <step> · <verdict or plan state>". */
export function adoptionLine(r: AdoptionRow): string {
  return `Adoption: ${stepLabel(r.step)} · ${planState(r)}`;
}

/** The rows of service: those whose Stage delivers it, else those whose object carries its name. */
export function rowsOfService(rows: AdoptionRow[], service: string): AdoptionRow[] {
  const byStage = rows.filter((r) => r.service === service);
  return byStage.length ? byStage : rows.filter((r) => !r.service && r.object.name === service);
}

/** The object as a reader names it: kind namespace/name, never a uid. */
export function objectLabel(r: AdoptionRow): string {
  return `${r.object.kind} ${r.object.namespace}/${r.object.name}`;
}

/** How many rows differ between two answers: changed, added or gone, keyed by object. */
export function updatesBetween(before: AdoptionRow[], after: AdoptionRow[]): number {
  const was = new Map(before.map((r) => [objectLabel(r), JSON.stringify(r)]));
  let n = 0;
  for (const r of after) {
    const k = objectLabel(r);
    if (was.get(k) !== JSON.stringify(r)) n++;
    was.delete(k);
  }
  return n + was.size;
}
