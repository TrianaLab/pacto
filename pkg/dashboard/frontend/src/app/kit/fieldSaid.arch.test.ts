// A field marked invalid says why: every result a form marks a field with (aria-invalid={<result>.invalid(<field>)}) is said
// in that form, at the field (<result>.of / .at) or through the form's one result (use:form, .why, .refused, .rules). The
// producers' install marked an unpinned package invalid and said nothing, while Plan the install stayed on (prod-test).
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : p.endsWith('.svelte') ? [p] : []; });
// the results a source marks fields with and never says
export function unsaid(src: string): string[] {
  const marks = new Set([...src.matchAll(/aria-invalid=\{(\w+)\.invalid\(/g)].map((m) => m[1]));
  return [...marks].filter((x) => !new RegExp(`\\b${x}\\.(of|at|why|refused|result|rules|reasons)\\b|use:form=\\{${x}\\}`).test(src));
}

it('the rule itself: a mark with no message fails, a said one passes', () => {
  expect(unsaid('<input aria-invalid={c.invalid(\'package\')}>')).toEqual(['c']);
  expect(unsaid('<input aria-invalid={c.invalid(\'package\')}>{#if c.of(\'package\')}<p class="ferr">{c.of(\'package\')}</p>{/if}')).toEqual([]);
  expect(unsaid('<section use:form={b}><select aria-invalid={b.invalid(\'adapter\')}></select></section>')).toEqual([]);
});

it('every field a form marks invalid is said why', () => {
  const bad = walk(SRC).flatMap((f) => unsaid(readFileSync(f, 'utf8')).map((x) => `${relative(SRC, f)}: ${x}`));
  expect(bad).toEqual([]);
});
