// H4 (R4-24, RC42): every term a screen explains comes from the one record (TERMS: the lexicon over GLOSS), the tooltip and
// the Glossary read the same line for it, and no two entries give one word two meanings.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { TERMS, GLOSSARY, glossaryEntry } from './kit.ts';
import { SYNONYMS } from './vocab.ts';

const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });

describe('one glossary record (H4, RC42)', () => {
  it('every Term a screen draws names an entry of the record', () => {
    const bad = files(join(__dirname, '..')).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/<Term\s+k="([^"]+)"/g)].filter((m) => !TERMS[m[1]]).map((m) => `${f.split('/src/')[1]}: ${m[1]}`));
    expect(bad).toEqual([]);
  });
  it('the Glossary says what the tooltip says for every word', () => {
    for (const e of GLOSSARY) { const t = TERMS[e.k]; if (t && t[0].toLowerCase() === e.t.toLowerCase()) expect(e.d, e.k).toBe(t[1]); }
  });
  it('no word has two meanings', () => {
    const by = new Map<string, Set<string>>();
    for (const [t, d] of Object.values(TERMS)) by.set(t.toLowerCase(), (by.get(t.toLowerCase()) ?? new Set()).add(d));
    expect([...by].filter(([, ds]) => ds.size > 1).map(([t]) => t)).toEqual([]);
  });
  it('every synonym a person searches with lands on its one entry, and the words round 4 met are explained', () => {
    for (const s of SYNONYMS) expect(glossaryEntry(s.replace('-', ' ')) ?? glossaryEntry(s), s).toBeTruthy();
    for (const k of ['child', 'conformance', 'floor', 'ownerClaim', 'target', 'filter']) expect(TERMS[k]?.[1], k).toBeTruthy();
    expect(TERMS.filter[0]).toBe('Lens');
  });
});
