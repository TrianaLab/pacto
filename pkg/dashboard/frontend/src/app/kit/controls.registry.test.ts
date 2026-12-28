// R17-27 (RC96): one name per control. Every action a control names has one label in the control registry (kit/words.ts W:
// Change owner, Take ownership, Discard draft, ...), and the spellings the audits retired are in RETIRED (dry.test.ts fails
// them). This fails a control (a button, an Act or a link) that writes a registry label as a literal instead of reading it
// from W, so the next page that renames its own copy ("Discard" beside "Discard draft") is caught before it diverges.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { W } from './words.ts';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') ? [p] : []; });
const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

it('every control names a registered action by the registry, never by a literal of its own', () => {
  const bad: string[] = [];
  for (const f of walk(APP)) {
    const s = readFileSync(f, 'utf8');
    for (const [k, label] of Object.entries(W)) if (new RegExp(`<(?:button|Act|a)\\b[^>]*>\\s*${esc(label)}\\s*</`).test(s)) bad.push(`${relative(APP, f)} writes "${label}": read W.${k}`);
  }
  expect(bad).toEqual([]);
});

it('the detector fires on a literal control label', () => {
  expect(new RegExp(`<(?:button|Act|a)\\b[^>]*>\\s*${esc(W.discardDraft)}\\s*</`).test('<button type="button" class="btn sm">Discard draft</button>')).toBe(true);
});

// R17-27 (RC96): a chip that looks pressable is one (a link, a button, a label of a control): a scope a page only states is a
// tag (the run records' scope chips were spans drawn as filter pills)
it('a filter chip (fchip) is a control, never a span that only states a scope', () => {
  const bad = walk(APP).filter((f) => /<(?:span|p|div|li)\b[^>]*class="[^"]*\bfchip\b/.test(readFileSync(f, 'utf8'))).map((f) => relative(APP, f));
  expect(bad).toEqual([]);
});
