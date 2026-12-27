// R13-19 (RC42): one glossary and name record. Every gate kind the UI draws (GATE_NAMES, the server's) has exactly one glossary entry,
// found by its name and by its type; one idea has one entry (compliance, never also conformance); the glossary's scope
// words are the scope control's own (Showing, Everything), never Me, My teams or Fleet; and the round 13 words testers
// met unexplained each have an entry.
import { it, expect } from 'vitest';
import { GLOSSARY, glossaryEntry } from './kit.ts';
import { GATE_NAMES, SCOPE_WORDS } from './vocab.ts';

it('every gate kind has one entry, by its name and by its type', () => {
  for (const [type, name] of Object.entries(GATE_NAMES)) {
    const byName = GLOSSARY.filter((e) => e.t.toLowerCase() === name.toLowerCase());
    expect(byName.length, name).toBe(1);
    // a type that is also a lexicon word (readiness) finds that word's entry, which explains it too
    expect(glossaryEntry(type), type).toBeTruthy();
    if (type !== 'readiness') expect(glossaryEntry(type)?.t, type).toBe(byName[0].t);
  }
});
it('one idea, one entry, and every title once', () => {
  const titles = GLOSSARY.map((e) => e.t.toLowerCase());
  expect(titles.filter((t, i) => titles.indexOf(t) !== i)).toEqual([]);
  expect(glossaryEntry('conformance')?.t).toBe(glossaryEntry('compliance')?.t);
  expect(glossaryEntry('claim')?.t).toBe('Request');
});
it("the glossary's scope words are the scope control's", () => {
  const text = GLOSSARY.map((e) => `${e.t}: ${e.d}`).join('\n');
  expect(text).not.toMatch(/\bMe or My teams\b|\bwith Fleet\b|\bscope Me\b/);
  expect(glossaryEntry(SCOPE_WORDS.label)?.d).toContain(SCOPE_WORDS.all);
  for (const w of ['me', 'my teams', 'fleet', 'everything']) expect(glossaryEntry(w)?.t, w).toBe(SCOPE_WORDS.label);
});
it('the round 13 words each have an entry', () => {
  for (const w of ['applier', 'ladder', 'temporary', 'advisory', 'inferred', 'not evaluated', 'contract bump', 'member', 'team member']) expect(glossaryEntry(w), w).toBeTruthy();
});
