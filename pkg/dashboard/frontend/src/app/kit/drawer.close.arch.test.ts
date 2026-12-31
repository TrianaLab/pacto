// One control per action per view: a drawer (kit/Drawer) closes by its header's ✕ (named Close, to its closeHref), so its
// foot never draws a second Close to the same place. The dependency drawer of a contract drew both, and so did every
// drawer of an advisory and of a run (duplicate-control). Its foot holds what else there is to do, or nothing.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : p.endsWith('.svelte') ? [p] : []; });
// the foot snippets a source passes to its drawers: an inline {#snippet foot()} right inside a <Drawer>, or one named by foot={name}
export function drawerFeet(src: string): string[] {
  const out: string[] = [];
  for (const m of src.matchAll(/<Drawer\b([^>]*)>(\s*\{#snippet foot\(\)\}([\s\S]*?)\{\/snippet\})?/g)) {
    if (m[3] !== undefined) out.push(m[3]);
    const named = m[1].match(/\bfoot=\{(\w+)\}/)?.[1];
    if (named) { const s = src.match(new RegExp(`\\{#snippet ${named}\\(\\)\\}([\\s\\S]*?)\\{/snippet\\}`)); if (s) out.push(s[1]); }
  }
  return out;
}
const closes = (foot: string) => />\s*Close\s*<\/(a|button)>|aria-label="Close"/.test(foot);

it('the rule itself: a foot Close fails, a foot of other actions passes', () => {
  expect(drawerFeet('<Drawer title="x" closeHref={c}>{#snippet foot()}<a class="btn" href={c}>Close</a>{/snippet}body</Drawer>').some(closes)).toBe(true);
  expect(drawerFeet('{#snippet f()}<AgentPrompt /><a class="btn" href={c}>Close</a>{/snippet}<Drawer title="x" closeHref={c} foot={f}>b</Drawer>').some(closes)).toBe(true);
  expect(drawerFeet('<Drawer title="x" closeHref={c}>{#snippet foot()}<a class="btn" href={o}>Open it</a>{/snippet}b</Drawer>').some(closes)).toBe(false);
});

it('no drawer draws a second Close beside its ✕', () => {
  const files = walk(SRC).filter((f) => readFileSync(f, 'utf8').includes('<Drawer'));
  expect(files.length).toBeGreaterThan(3);
  const bad = files.filter((f) => drawerFeet(readFileSync(f, 'utf8')).some(closes)).map((f) => relative(SRC, f));
  expect(bad, 'the header ✕ is the drawer\'s one Close').toEqual([]);
  // the ✕ is there to rely on
  expect(readFileSync(join(SRC, 'app', 'kit', 'Drawer.svelte'), 'utf8')).toMatch(/<a class="icon-btn" href=\{closeHref\} aria-label="Close">/);
});
