// RC99 (R15-10): data that arrives after the first render is drawn when it arrives. Every section reads through the
// reactive fact/store path (data/fact.svelte.ts, $state), which redraws it when the answer lands. A read held back
// until a browser event nobody is bound to cause (the element scrolled into view, the main thread idle) is the class
// that left "postgresql versions" undrawn until an unrelated fold scrolled the page: a full-page view, find-in-page, a
// screen reader and a newcomer who does not scroll never see it. No source file may hold a read behind such a trigger,
// so none may construct one. (A plain `let` assigned late is the other way to miss a redraw: svelte-check's
// non_reactive_update warning, run with --fail-on-warnings, refuses it.)
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(svelte|ts)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const ONE_SHOT = /\bnew\s+IntersectionObserver\b|\brequestIdleCallback\s*\(/g;

it('no read waits for the page to be scrolled to it or for the browser to go idle (RC99)', () => {
  const bad = files(SRC).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(ONE_SHOT)].map((m) => `${relative(SRC, f)}: ${m[0]}`));
  expect(bad).toEqual([]);
});

// RC60: a read's answer lands in a $state whole, and null is that answer's unknown (Pacto could not read it): the state
// starts undefined (still reading), never null, or the page draws "unknown" (Connect's "see the list in Settings" beside
// the allowed hosts) while the answer is only on its way. A reset before a new read is undefined too.
const NULL_START = /let (\w+) = \$state<[^;]*?>\(null\)/g;
export const nullStarts = (src: string): string[] => [...src.matchAll(NULL_START)].map((m) => m[1]).filter((v) => new RegExp(`\\.then\\(\\(?(\\w+)\\)? => \\(?${v} = \\1\\s*[),;]`).test(src));
it('a state a read lands in whole starts undefined, never as its unknown null (RC60)', () => {
  expect(nullStarts("let a = $state<string[] | null>(null); void read().then((h) => (a = h));"), 'self-test: the Connect allowed-hosts shape').toEqual(['a']);
  expect(nullStarts("let a = $state<string[] | null>(); void read().then((h) => (a = h), () => (a = null));")).toEqual([]);
  const bad = files(SRC).flatMap((f) => nullStarts(readFileSync(f, 'utf8')).map((v) => `${relative(SRC, f)}: ${v}`));
  expect(bad).toEqual([]);
});
