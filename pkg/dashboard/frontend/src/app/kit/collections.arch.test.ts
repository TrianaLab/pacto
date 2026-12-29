// A collection's items are list items (W1, #706 text diet and fact-divergence rule 7 "once"). Cards, drill causes and any
// grid of repeated items are a list: the container is a ul or ol (or a FactList, which draws one), each item an li. Read
// by assistive tech as "list, N items"; and the divergence detector reads a sentence or an action repeated on every item as
// the list's own rhythm, never as a page saying one fact twice. A card grid drawn as divs and articles said "Used by 3
// services" or "Accept" once per card, and rule 7 failed /offerings, the drafts and the drill on it.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') ? [p] : []; });
const code = (s: string) => s.replace(/<!--[^]*?-->/g, '');
// the classes a collection of repeated items is drawn with
const COLLECTION = /\b(cards|dcauses)\b/;

it('every card grid and cause list is a list, its items list items', () => {
  const bad: string[] = [];
  for (const f of walk(APP)) {
    const s = code(readFileSync(f, 'utf8'));
    for (const m of s.matchAll(/<([A-Za-z][\w:.-]*)\b[^>]*?\b(?:class|cls)="([^"]*)"/g)) {
      if (!COLLECTION.test(m[2])) continue;
      if (!/^(ul|ol|FactList|PagedList)$/.test(m[1])) bad.push(`${relative(APP, f)}: <${m[1]} class="${m[2]}"> holds repeated items: draw it as a ul or ol of li`);
    }
    // a card of a grid is an li of it, or the one child of one
    for (const m of s.matchAll(/class="cards[^"]*">\s*\{#each [^}]*\}\s*<([A-Za-z]+)/g)) if (m[1] !== 'li') bad.push(`${relative(APP, f)}: a card grid draws <${m[1]}> items: draw each as an li`);
  }
  expect(bad).toEqual([]);
});
