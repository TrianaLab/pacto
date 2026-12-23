// One glossary record (W29, RC42): a screen names each setting and action by the glossary's term (kit/vocab.ts LEXICON),
// never by a synonym a person may search with (SYNONYMS, each an alias of its term). This walks the copy of every
// component (its markup outside script and style, and the strings it renders), so a synonym that comes back fails here.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { SYNONYMS, ALIASES } from './kit/vocab.ts';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
// the copy of a component: the text between its tags, its attribute words a person reads (title, aria-label, placeholder)
// and the quoted strings inside {…}; never an identifier, a data- attribute or an id
const copyOf = (s: string) => {
  const m = s.replace(/<script[\s\S]*?<\/script>/g, '').replace(/<style[\s\S]*?<\/style>/g, '').replace(/<!--[\s\S]*?-->/g, '');
  const text = [...m.matchAll(/>([^<>]+)</g)].map((x) => x[1].replace(/\{[^}]*\}/g, (e) => ' ' + [...e.matchAll(/'([^']*)'|`([^`]*)`/g)].map((q) => q[1] ?? q[2]).filter((q) => / /.test(q)).join(' ') + ' '));
  const attrs = [...m.matchAll(/\b(?:title|aria-label|placeholder|label)="([^"{]+)"/g)].map((x) => x[1]);
  return [...text, ...attrs].join(' \n ');
};

describe('copy says each term the one way the glossary does (W29, RC42)', () => {
  it('every synonym is an alias of a glossary term', () => {
    for (const s of SYNONYMS) expect(ALIASES[s.replace(/-/g, ' ')] ?? ALIASES[s], s).toBeTruthy();
  });
  it('no component copy uses a synonym', () => {
    const re = new RegExp(`(?<![\\w-])(${SYNONYMS.map((s) => s.replace(/-/g, '\\-')).join('|')})(?![\\w-])`, 'i');
    const bad = files(SRC).flatMap((f) => { const c = copyOf(readFileSync(f, 'utf8')); const m = c.match(re); return m ? [`${relative(SRC, f)}: ${m[0]}`] : []; });
    expect(bad).toEqual([]);
  });
});
