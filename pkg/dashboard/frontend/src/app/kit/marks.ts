// RC40 (audit r3 W32, B6), the one list of marks: every mark a drawing, a legend or a chip shows comes from here with the
// words that explain it where it sits, so a legend entry never names a mark in a word only its author understands
// ("has it", "on its own"). marks.test.ts fails on a legend entry not in this list and on a mark whose words are under
// three words long.
import { plural } from '../../lib/format.ts';
export type Mark = { glyph: string; says: string };
export const MARKS = {
  moving: { glyph: '→', says: 'moving to the next environment' },
  waiting: { glyph: '⧗', says: 'changes waiting at a step' },
  checks: { glyph: '', says: 'checks a change passes on a step' },
  stopped: { glyph: '▲', says: 'stopped: something keeps it from moving' },
  auto: { glyph: '⏩', says: 'goes on without waiting for a person' },
  runs: { glyph: '●', says: 'the environment runs this version' },
  unknown: { glyph: '○', says: 'a target that reports no state yet' },
  connect: { glyph: '○', says: 'drag from this ring to connect it to another block' },
} as const satisfies Record<string, Mark>;
export type MarkKey = keyof typeof MARKS;
export const markSays = (k: MarkKey) => MARKS[k].says;

// R12-24 (RC40): a number drawn on a mark says its unit, and a legend counts the rows the drawing draws. unitOf: the
// unit word of n (consumer, consumers); legendBuckets: the drawn rows grouped by key, every key seen kept (an environment
// a legend's author did not list, such as test, gets its own bucket after the listed ones), so the buckets always sum to
// the drawn rows.
export const unitOf = (n: number, unit: string, many = `${unit}s`) => (n === 1 ? unit : many);
export function legendBuckets<T>(rows: readonly T[], key: (r: T) => string, order: readonly string[] = []): { k: string; n: number }[] {
  const m = new Map<string, number>(order.map((k) => [k, 0]));
  for (const r of rows) m.set(key(r), (m.get(key(r)) ?? 0) + 1);
  return [...m].filter(([, n]) => n > 0).map(([k, n]) => ({ k, n }));
}

// namedOf (R13-21, RC40): the names a count beside a drawing or a sentence lists, with '+N more' for the rest, so the names
// shown and the more always add up to the count said ("4 of 32 did not answer (a, b, c and 1 more)"), never 3 names for 4
export function namedOf(names: readonly string[], total: number, one = 'name'): string {
  const shown = names.slice(0, Math.min(names.length, total)), more = Math.max(0, total - shown.length);
  if (!shown.length) return more ? `${more} unnamed` : '';
  return more ? `${shown.join(', ')} and ${plural(more, `more ${one}`)}` : shown.length > 1 ? `${shown.slice(0, -1).join(', ')} and ${shown.at(-1)}` : shown[0];
}
