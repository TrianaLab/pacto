// A served figure read inside untrack() is read once and never again (r5 C6): FleetMap wrote its focus sentence in an
// effect's untrack, so it said "… call it" for as long as the focus lasted, though service.callers landed a moment later.
// Every component (.svelte) that says a fact reads it where Svelte tracks it (a $derived, the markup): no untrack(...) body
// in a component calls fact() or factSaid(). The fact store itself (data/fact.svelte.ts) is a module, not a reader.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : p.endsWith('.svelte') ? [p] : []; });
// the balanced argument list of every untrack( call in src
export function untrackedBodies(src: string): string[] {
  const out: string[] = [];
  for (let at = src.indexOf('untrack('); at >= 0; at = src.indexOf('untrack(', at + 1)) {
    if (/[\w.]$/.test(src.slice(0, at))) continue;
    let d = 0, k = at + 'untrack'.length;
    for (; k < src.length; k++) { if (src[k] === '(') d++; else if (src[k] === ')' && --d === 0) break; }
    out.push(src.slice(at, k + 1));
  }
  return out;
}
const readsFact = (body: string) => /(?<![\w.])(fact|factSaid)\(/.test(body);

it('the rule itself: a fact read in untrack fails, one in a $derived passes', () => {
  expect(untrackedBodies("$effect(() => { untrack(() => { live = factSaid(fact('a', {})); }); });").some(readsFact)).toBe(true);
  expect(untrackedBodies("const live = $derived(factSaid(fact('a', {}))); $effect(() => { untrack(() => { tip = null; }); });").some(readsFact)).toBe(false);
  expect(untrackedBodies("const x = myuntrack(() => fact('a'));")).toEqual([]);
});

it('no component reads a served fact inside untrack, where it would never update', () => {
  const files = walk(APP);
  expect(files.length).toBeGreaterThan(100);
  const bad = files.flatMap((f) => untrackedBodies(readFileSync(f, 'utf8')).filter(readsFact).map((b) => `${relative(APP, f)}: ${b.slice(0, 120)}`));
  expect(bad, 'read the fact in a $derived (or the markup) so the words follow it as it lands').toEqual([]);
}, 60_000);
