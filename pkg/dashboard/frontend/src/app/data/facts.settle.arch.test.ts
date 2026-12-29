// A served fact lands after turns of the event loop (the client's request batch, the request, its answer), never after a
// count of microtasks. drill.test.ts, arrives.test.ts and delivery.test.ts each settled a page that reads facts with
// `for (…) await Promise.resolve()`: when the client took one more turn to ask (a mock that throws reads as a failed read),
// each page was asserted while its figures still read "…". Every test that serves facts (facts.testkit, or a mock of
// api.facts) settles them through facts.testkit: its settle, or factsIdle before any counted microtasks.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.test\.ts$/.test(p) ? [p] : []; });
const servesFacts = (src: string) => /facts\.testkit|api, 'facts'|api\.facts\b/.test(src);
// a counted loop whose every await is a microtask (Svelte's tick() or Promise.resolve()), with no macrotask on its line
// and not after factsIdle() (microtasks until the client's own count of reads on their way is zero) or checksIdle() (event-loop
// turns until no form check is on its way, then four more)
export function microtaskLoops(src: string): string[] {
  const micro = /\bconst tick = /.test(src) ? /^await Promise\.resolve\(\)$/ : /^await (tick\(\)|Promise\.resolve\(\))$/;
  return src.split('\n').filter((l) => {
    const m = /for \(let \w+ = 0; \w+ < \d+; \w+\+\+\)\s*(\{[^}]*\}|[^;]*;)/.exec(l);
    if (!m) return false;
    const awaits = m[1].match(/await [^;]+/g) ?? [];
    return awaits.length > 0 && awaits.every((a) => micro.test(a.trim())) && !/setTimeout|advanceTimers|waitFor|runAllTimers|factsIdle\(\)|checksIdle\(\)/.test(l);
  });
}

it('the rule itself: a microtask-counting loop fails, one that yields to the event loop passes', () => {
  expect(microtaskLoops('for (let i = 0; i < 5; i++) await Promise.resolve();')).toHaveLength(1);
  expect(microtaskLoops('const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };')).toHaveLength(1);
  expect(microtaskLoops('for (let i = 0; i < 4; i++) { await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); }')).toEqual([]);
  expect(microtaskLoops('for (let i = 0; i < 4; i++) await settle();')).toEqual([]);
  expect(microtaskLoops('const settle = async () => { await factsIdle(); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };')).toEqual([]);
  expect(microtaskLoops('const tick = async () => { await new Promise((r) => setTimeout(r, 0)); };\nfor (let i = 0; i < 3; i++) { await tick(); }')).toEqual([]);
});

it('every test that serves facts settles them through facts.testkit, never by counting microtasks', () => {
  const files = walk(SRC).filter((f) => !f.endsWith('.arch.test.ts') && servesFacts(readFileSync(f, 'utf8')));
  expect(files.length).toBeGreaterThan(20);
  const bad = files.flatMap((f) => microtaskLoops(readFileSync(f, 'utf8')).map((l) => `${relative(SRC, f)}: ${l.trim().slice(0, 120)}`));
  expect(bad, "await settle() from data/facts.testkit.ts: a read lands after turns of the event loop").toEqual([]);
}, 60_000);
