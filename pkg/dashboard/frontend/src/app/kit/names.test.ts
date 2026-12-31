// The dashboard's names come from the glossary (product review #706, C1): every nav label and Build card title a screen
// shows is some row's dashboard label (pkg/glossary/names.yaml, mirrored in names.json), and every retired word a person
// still searches with lands on a lexicon entry.
import { describe, it, expect } from 'vitest';
import NAMES from '../../lib/generated/names.json' with { type: 'json' };
import { SECTION_LABEL } from '../ui.svelte.ts';
import { BUILD_DOORS, COMBINE, LEXICON, ALIASES, BANNED, GATE_SIDES, PLATFORM_PARTS, SETTINGS_TAB_NAMES } from './vocab.ts';
import { CF_GOALS } from '../data/api/arrives.ts';

describe('the dashboard names come from the glossary (#706 C1)', () => {
  it('every nav label, Build door, combine card, create goal and gate side is a glossary row label', () => {
    const labels = new Set(NAMES.labels);
    const shown = [...Object.values(SECTION_LABEL), ...BUILD_DOORS.map((d) => d.t), COMBINE.t, ...CF_GOALS.map((g) => g[1]), ...Object.values(GATE_SIDES), ...Object.values(PLATFORM_PARTS), ...Object.values(SETTINGS_TAB_NAMES)];
    expect(shown.filter((l) => !labels.has(l))).toEqual([]);
  });
  it('every retired word a person searches with lands on a lexicon entry', () => {
    for (const [w, k] of Object.entries(NAMES.aliases)) {
      expect(LEXICON[k as keyof typeof LEXICON], `${w} → ${k}`).toBeTruthy();
      expect(ALIASES[w], w).toBe(k);
    }
  });
  it("the copy bans open with the glossary words, and the lexicon's own bans name no glossary word", () => {
    expect(BANNED.slice(0, NAMES.banned.length).map(([r, re]) => [r, re.source, re.flags])).toEqual(NAMES.banned.map((b) => [b.rule, b.word, b.flags]));
    // a hand-written ban or alias over a word a person searches the glossary with is a name: it belongs in its glossary row
    const own = BANNED.slice(NAMES.banned.length);
    const words = [...NAMES.synonyms, ...Object.keys(NAMES.aliases)];
    expect(own.flatMap(([r, re]) => words.filter((w) => re.test(w)).map((w) => `${r}: ${w}`))).toEqual([]);
    expect(own.map(([r]) => r).filter((r) => NAMES.banned.some((b) => b.rule === r))).toEqual([]);
  });
});
