// The class test of copy-lint's cli-text rule over the markup (crawl audit 2026-12-31: the Audit log's Export menu said
// "pacto fleet audit verify <file> re-checks it" in a .mono span): a pacto command reaches a person only through the Code
// view or Ask an agent, so no component's markup text names one outside <code>, <pre> or <textarea>, the places the
// crawler reads as code. Judged by the journeys' own copy-lint rule.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';
import { RULES } from '../../e2e-functional/copy-lint.mjs';

const SRC = join(__dirname, '..');
const CLI = RULES.find(([r]) => r === 'cli-text')![1];
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
const CODE = new Set(['code', 'pre', 'textarea']);
// the text a component draws: its markup's Text nodes outside code, pre and textarea, each element's run joined so a
// command split across a tag ("pacto <b>fleet</b>") still reads whole
const runs = (src: string): string[] => {
  const out: string[] = [];
  const walk = (n: unknown, acc: string[]): void => {
    if (Array.isArray(n)) { n.forEach((x) => walk(x, acc)); return; }
    if (!n || typeof n !== 'object') return;
    const o = n as { type?: string; name?: string; data?: string; fragment?: unknown; nodes?: unknown };
    if (o.type === 'Text') { acc.push(o.data ?? ''); return; }
    if (o.type === 'RegularElement' && CODE.has(o.name ?? '')) return;
    if (o.type === 'ExpressionTag' || o.type === 'Comment') { acc.push(' '); return; }
    for (const [k, v] of Object.entries(o)) if (k !== 'attributes' && v && typeof v === 'object') walk(v, acc);
  };
  const root = parse(src, { modern: true }) as unknown as { fragment: unknown };
  const acc: string[] = []; walk(root.fragment, acc); out.push(acc.join('').replace(/\s+/g, ' '));
  return out;
};

describe('page copy names no pacto command (copy-lint cli-text)', () => {
  it('the rule reads the class it guards', () => {
    expect(runs('<p>Each row carries it; <span class="mono">pacto fleet audit verify &lt;file&gt;</span> re-checks it.</p>').some((t) => CLI.test(t))).toBe(true);
    expect(runs('<p>Run <code>pacto fleet audit verify x</code> to check it.</p>').some((t) => CLI.test(t))).toBe(false);
  });
  it('no component draws one outside code', () => {
    const bad = files(SRC).flatMap((f) => runs(readFileSync(f, 'utf8')).filter((t) => CLI.test(t)).map((t) => `${relative(SRC, f)}: ${t.slice(Math.max(0, t.search(CLI) - 40), t.search(CLI) + 50)}`));
    expect(bad).toEqual([]);
  });
});
