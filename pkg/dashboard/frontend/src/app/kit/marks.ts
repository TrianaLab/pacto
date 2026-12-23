// RC40 (audit r3 W32, B6), the one list of marks: every mark a drawing, a legend or a chip shows comes from here with the
// words that explain it where it sits, so a legend entry never names a mark in a word only its author understands
// ("has it", "on its own"). marks.test.ts fails on a legend entry not in this list and on a mark whose words are under
// three words long.
export type Mark = { glyph: string; says: string };
export const MARKS = {
  moving: { glyph: '→', says: 'moving to the next environment' },
  waiting: { glyph: '⧗', says: 'changes waiting at a step' },
  checks: { glyph: '', says: 'checks a change passes on a step' },
  stopped: { glyph: '▲', says: 'stopped: something keeps it from moving' },
  auto: { glyph: '⏩', says: 'goes on without waiting for a person' },
  runs: { glyph: '●', says: 'the environment runs this version' },
  unknown: { glyph: '○', says: 'unknown: Pacto cannot tell what runs there' },
  connect: { glyph: '○', says: 'drag from this ring to connect it to another block' },
} as const satisfies Record<string, Mark>;
export type MarkKey = keyof typeof MARKS;
export const markSays = (k: MarkKey) => MARKS[k].says;
