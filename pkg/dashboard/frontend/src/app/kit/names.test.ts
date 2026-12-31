// The dashboard's names come from the glossary (product review #706, C1): every nav label and Build card title a screen
// shows is some row's dashboard label (pkg/glossary/names.yaml, mirrored in names.json), and every retired word a person
// still searches with lands on a lexicon entry.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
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
  // #706 4.1: the service page's doors and the Changes tab's controls say glossary labels, and their sources say them
  it('the service page and the Changes tab say glossary labels', () => {
    const labels = new Set(NAMES.labels);
    const said: [string, string[]][] = [['views/entity/ViewService.svelte', ['Add or change what it uses']], ['kit/acting.ts', ['Edit']], ['views/changes/ViewChanges.svelte', ['What changed', 'Paste or upload a contract', 'See who it breaks']],
      // #706 C8, B8: To decide's lanes and Delivery's Not delivered yet with its one deliver step
      ['kit/TodoRail.svelte', ['To decide', 'Decide', 'Agent drafts']], ['views/delivery/DlvNow.svelte', ['Not delivered yet']], ['views/delivery/DeliverFirst.svelte', ['Deliver to']]];
    for (const [f, ls] of said) for (const l of ls) {
      expect(labels.has(l), l).toBe(true);
      expect(readFileSync(join(__dirname, '..', f), 'utf8'), `${f} says ${l}`).toContain(l);
    }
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
