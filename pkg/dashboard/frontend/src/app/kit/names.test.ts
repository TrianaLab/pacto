// The dashboard's names come from the glossary (product review #706, C1): every nav label and Build card title a screen
// shows is some row's dashboard label (pkg/glossary/names.yaml, mirrored in names.json), and every retired word a person
// still searches with lands on a lexicon entry.
import { describe, it, expect } from 'vitest';
import NAMES from '../../lib/generated/names.json' with { type: 'json' };
import { SECTION_LABEL } from '../ui.svelte.ts';
import { BUILD_DOORS, COMBINE, LEXICON, ALIASES, BANNED } from './vocab.ts';
import { CF_GOALS } from '../data/api/arrives.ts';

describe('the dashboard names come from the glossary (#706 C1)', () => {
  it('every nav label, Build door, combine card and create goal is a glossary row label', () => {
    const labels = new Set(NAMES.labels);
    const shown = [...Object.values(SECTION_LABEL), ...BUILD_DOORS.map((d) => d.t), COMBINE.t, ...CF_GOALS.map((g) => g[1])];
    expect(shown.filter((l) => !labels.has(l))).toEqual([]);
  });
  it('every retired word a person searches with lands on a lexicon entry', () => {
    for (const [w, k] of Object.entries(NAMES.aliases)) {
      expect(LEXICON[k as keyof typeof LEXICON], `${w} → ${k}`).toBeTruthy();
      expect(ALIASES[w], w).toBe(k);
    }
  });
  it('every retired word the copy checks hold is banned in the copy', () => {
    const rules = new Set(BANNED.map(([r]) => r));
    expect(NAMES.banned.filter((b) => !rules.has(b.rule)).map((b) => b.rule)).toEqual([]);
  });
});
