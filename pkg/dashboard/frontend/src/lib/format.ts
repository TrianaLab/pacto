/** Shared formatting/classification helpers used across views. */

/** The badge class a status is drawn in. `reference` shares the info colours. */
export type StatusClass = 'ok' | 'warn' | 'err' | 'info' | 'neutral' | 'reference';

/**
 * Every compliance status: the one wording it is shown under and the one tone it is
 * drawn in, decided together.
 *
 * They were three tables — the badge class here, the legend tone in distributions.ts
 * and the node colour in graph.ts — and they disagreed. "Unknown" was a blue badge on a
 * row, an amber swatch in the legend above it and a grey node in the graph beside it:
 * one state, three colours, one screen. Unknown is neutral and drawn as the grey hatch
 * (isUnknownStatus): a target Pacto cannot evaluate is an open question, never a status
 * tone and never green, and the hatch keeps it from reading as the benign flat grey of
 * "Not evaluated", where nothing is running to evaluate.
 */
const STATUS_META: Record<string, { label: string; tone: StatusClass }> = {
  Compliant: { label: 'Compliant', tone: 'ok' },
  Warning: { label: 'Warning', tone: 'warn' },
  // Sentence case, matching the attention vocabulary these badges sit beside. The
  // Title-Case-With-Hyphens forms were transliterations of the wire enum, so one screen
  // could show "Not compliant" as a triage category and "Non-Compliant" as the badge on
  // the very service it was describing.
  NonCompliant: { label: 'Not compliant', tone: 'err' },
  Invalid: { label: 'Invalid', tone: 'err' },
  Unknown: { label: 'Unknown', tone: 'neutral' },
  Reference: { label: 'Reference', tone: 'reference' },
  NotEvaluated: { label: 'Not evaluated', tone: 'neutral' },
};

export function statusClass(status: string | undefined): StatusClass {
  return STATUS_META[status || '']?.tone || 'neutral';
}

/**
 * The tone a status is drawn in on a surface whose palette has no separate reference
 * swatch — because there is no separate colour: `.badge-reference` IS the info colours
 * (components.css). The distribution legends, the ranked bars and the graph canvas all
 * read this, so the mapping is stated once instead of guessed three times.
 */
export function statusTone(status: string | undefined): Exclude<StatusClass, 'reference'> {
  const c = statusClass(status);
  return c === 'reference' ? 'info' : c;
}

// ── Counts ──

const COUNT = new Intl.NumberFormat('en-US');

/** formatCount groups a count's thousands, so 12431 reads 12,431. */
export function formatCount(n: number): string {
  return COUNT.format(n);
}

/**
 * countOf is a count with its noun in the matching form: "1 consumer", "2 consumers",
 * "1,500 Stages". The plural is the singular plus "s" unless one is given.
 */
export function countOf(n: number, one: string, many: string = `${one}s`): string {
  return `${formatCount(n)} ${n === 1 ? one : many}`;
}

/** actorWord: who acted, as a person reads it. Each Kubernetes service account (system:serviceaccount:<ns>:<name>) in
 * the text reads as the agent named <name>; the full identity stays for Details and tooltips. */
// Pacto's own controllers (pacto-operator-delivery and its siblings) read as Pacto (r4 M12).
export const actorWord = (who: string): string => who.replace(/system:serviceaccount:[^:\s]+:([^\s,;]+)/g, (_, n: string) => (/^pacto-operator\b/.test(n) ? 'Pacto' : `${n} (agent)`));
