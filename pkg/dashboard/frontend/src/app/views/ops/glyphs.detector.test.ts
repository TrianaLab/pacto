// R8-36: the class detector of a glyph button with no visible name. Every icon button of lane ax's views (✎, ✕ and the
// like) carries a title, so a pointer reader sees what it does, as a screen reader hears its aria-label.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const VIEWS = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
describe('every glyph button names itself (R8-36)', () => {
  it('an icon button in Audit, Delivery and Changes carries a title', () => {
    const bad = ['ops', 'delivery', 'changes'].flatMap((d) => files(join(VIEWS, d))).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/<button[^>]*class="icon-btn[^"]*"[^>]*>/g)].filter((m) => !/\btitle=/.test(m[0])).map((m) => `${f}: ${m[0].slice(0, 80)}`));
    expect(bad).toEqual([]);
  });
});
