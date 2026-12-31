// One glossary record (W29, RC42): a screen names each setting and action by the glossary's term (kit/vocab.ts LEXICON),
// never by a synonym a person may search with (SYNONYMS, each an alias of its term). This walks the copy of every
// component (its markup outside script and style, and the strings it renders), so a synonym that comes back fails here.
import { gateLabel } from './data/api/delivery.ts';
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';
import { SYNONYMS, ALIASES, BANNED } from './kit/vocab.ts';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
// the copy of a component: the text between its tags, its attribute words a person reads (title, aria-label, placeholder)
// and the quoted strings inside {…}; never an identifier, a data- attribute or an id, nor the code after an arrow's =>
const copyOf = (s: string) => {
  // script, style and comments cut by the Svelte parser's own ranges, never a regex over HTML
  const r = parse(s, { modern: true });
  const cuts: { start: number; end: number }[] = [r.instance, r.module, r.css].filter((c) => !!c);
  const visit = (n: unknown) => { if (Array.isArray(n)) n.forEach(visit); else if (n && typeof n === 'object') { if ((n as { type?: string }).type === 'Comment') cuts.push(n as { start: number; end: number }); else Object.values(n).forEach(visit); } };
  visit(r.fragment);
  let m = s;
  for (const c of cuts.sort((a, b) => b.start - a.start)) m = m.slice(0, c.start) + m.slice(c.end);
  const text = [...m.matchAll(/(?<!=)>([^<>]+)</g)].map((x) => x[1].replace(/\{[^}]*\}/g, (e) => ' ' + [...e.matchAll(/'([^']*)'|`([^`]*)`/g)].map((q) => q[1] ?? q[2]).filter((q) => / /.test(q)).join(' ') + ' '));
  const attrs = [...m.matchAll(/\b(?:title|aria-label|placeholder|label)="([^"{]+)"/g)].map((x) => x[1]);
  return [...text, ...attrs].join(' \n ');
};

describe('copy says each term the one way the glossary does (W29, RC42)', () => {
  it('every synonym is an alias of a glossary term', () => {
    for (const s of SYNONYMS) expect(ALIASES[s.replace(/-/g, ' ')] ?? ALIASES[s], s).toBeTruthy();
  });
  it('no component copy uses a synonym', () => {
    const re = new RegExp(`(?<![\\w-])(${SYNONYMS.map((s) => s.replace(/[.*+?^${}()|[\]\\-]/g, '\\$&')).join('|')})(?![\\w-])`, 'i');
    const bad = files(SRC).flatMap((f) => { const c = copyOf(readFileSync(f, 'utf8')); const m = c.match(re); return m ? [`${relative(SRC, f)}: ${m[0]}`] : []; });
    expect(bad).toEqual([]);
  });
  // the words the lexicon replaces (BANNED, with the glossary's retired dashboard-copy words): e2e/lexicon.spec.ts finds
  // one only on a route whose data draws it (a chip shown only while a change waits), so the source copy is held here
  it('no component copy says a word the lexicon replaces', () => {
    const bad = files(SRC).flatMap((f) => { const c = copyOf(readFileSync(f, 'utf8')); return BANNED.flatMap(([r, re]) => { const m = c.match(re); return m ? [`${relative(SRC, f)}: ${r}: ${m[0]}`] : []; }); });
    expect(bad).toEqual([]);
  });
});

// R6-29 (RC42): every word Home's headings, lenses and drills name is in the Glossary, defined once
import { GLOSSARY as GL } from './kit/kit.ts';
import { it as itG, expect as exG } from 'vitest';
itG('Home\'s words are each one Glossary entry (R6-29)', () => {
  for (const w of ['readiness', 'compliance', 'external system', 'data source', 'Stage', 'gate', 'ladder', 'Who approves', 'Found running']) {
    const hits = GL.filter((e) => e.t.toLowerCase() === w.toLowerCase());
    exG(hits.length, w).toBe(1);
  }
});

// R12-22 (RC42): every term a screen marks (Term, GlossTip data-term) and every gate kind's one name is a Glossary entry
import { TERMS } from './kit/kit.ts';
import { GATE_NAMES } from './kit/vocab.ts';
itG('every marked term and every gate kind is in the Glossary (R12-22)', () => {
  const marked = new Set(files(SRC).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/<Term k="([^"]+)"|data-term="([^"{]+)"/g)].map((m) => m[1] ?? m[2])));
  exG([...marked].filter((k) => !TERMS[k])).toEqual([]);
  const names = new Set(Object.values(GATE_NAMES).map((n) => n.toLowerCase()));
  exG([...names].filter((n) => !GL.some((e) => e.t.toLowerCase() === n || e.aka.includes(n)) && !GL.some((e) => n.startsWith(e.t.toLowerCase()))), 'each gate kind name has its entry').toEqual([]);
  for (const w of ['SBOM', 'Member channel', 'Progressive rollout']) exG(GL.filter((e) => e.t === w).length, w).toBe(1);
  // one name per gate kind: its chip says the same word as its name
  for (const t of ['waves', 'budget', 'errorBudget', 'progressive']) exG(gateLabel(t)).toBe('rollout');
});

// R14-21 (RC42): one record per concept. The Who approves levels are worded by kit/vocab.ts WHO_APPROVES alone: no other
// source words a level ('only advises' beside 'a person approves every change' named one level two ways).
import { WHO_APPROVES } from './kit/vocab.ts';
import { readdirSync as rd14, readFileSync as rf14, statSync as st14 } from 'node:fs';
import { join as j14 } from 'node:path';
it('R14-21: every surface words a Who approves level from the one record', () => {
  const files: string[] = [];
  const walk = (d: string) => { for (const f of rd14(d)) { const p = j14(d, f); if (st14(p).isDirectory()) walk(p); else if (/\.(ts|svelte)$/.test(p) && !/\.test\.ts$/.test(p)) files.push(p); } };
  walk(__dirname);
  const OLD = /only advises|advice only|observe only|on its own for non-breaking changes/;
  const twice = files.filter((f) => !f.endsWith('kit/vocab.ts')).filter((f) => { const s = rf14(f, 'utf8'); return OLD.test(s) || Object.values(WHO_APPROVES).some((v) => s.includes(`'${v.name}'`) || s.includes(`'${v.does}'`)); });
  expect(twice.map((f) => f.slice(__dirname.length + 1))).toEqual([]);
});
