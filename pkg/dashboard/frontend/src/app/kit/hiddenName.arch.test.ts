// A control drawn as an icon names itself once: its tooltip (title) and its visually hidden name say the same words. The
// Path to production's "+" said "Add an environment here" on hover and "Add an environment between test and prod on main"
// to a screen reader (the vqa no-name rule), so a sighted reader and a listener heard two different controls.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : p.endsWith('.svelte') ? [p] : []; });
// the controls whose title and visually hidden copy differ: an <a> or <button> carrying title="…" whose own content holds
// <span class="visually-hidden">…</span> (markup as written: the same template reads the same words)
export function twoNames(src: string): string[] {
  const out: string[] = [];
  for (const m of src.matchAll(/<(a|button)\b([^>]*?)\btitle="([^"]*)"([^>]*)>([\s\S]*?)<\/\1>/g)) {
    const hid = m[5].match(/<span class="visually-hidden">([\s\S]*?)<\/span>/)?.[1];
    if (hid !== undefined && hid.trim() !== m[3].trim()) out.push(`title "${m[3].slice(0, 50)}" vs hidden "${hid.slice(0, 50)}"`);
  }
  return out;
}

it('the rule itself: two names fail, one name passes', () => {
  expect(twoNames('<a class="ld-plus" href={h} title="Add an environment here"><span aria-hidden="true">+</span><span class="visually-hidden">Add an environment after {a} on {n}</span></a>')).toHaveLength(1);
  expect(twoNames('<a href={h} title="Add after {a}"><span aria-hidden="true">+</span><span class="visually-hidden">Add after {a}</span></a>')).toEqual([]);
});

it('no icon control has a tooltip that differs from its hidden name', () => {
  const bad = walk(SRC).flatMap((f) => twoNames(readFileSync(f, 'utf8')).map((x) => `${relative(SRC, f)}: ${x}`));
  expect(bad).toEqual([]);
});
