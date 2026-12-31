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

// an object's kind and name joined with a slash (Application/payments-service) is a raw reference, which copy-lint reads
// as a media type (media-type-any): copy says the kind, then the name (crawl 2026-12-31, x-sources-touched)
const kindSlash = (src: string): string[] => {
  const out: string[] = [];
  const walk = (n: unknown): void => {
    if (Array.isArray(n)) { n.forEach((b, i) => { const a = n[i - 1] as { type?: string; start: number; end: number } | undefined, c = n[i + 1] as typeof a; const t = b as { type?: string; data?: string }; if (t?.type === 'Text' && t.data === '/' && a?.type === 'ExpressionTag' && c?.type === 'ExpressionTag' && /kind\b/i.test(src.slice(a.start, a.end))) out.push(src.slice(a.start, c.end)); walk(b); }); return; }
    if (!n || typeof n !== 'object') return;
    const o = n as { type?: string; name?: string };
    if (o.type === 'RegularElement' && CODE.has(o.name ?? '')) return;
    for (const [k, v] of Object.entries(o)) if (k !== 'attributes' && v && typeof v === 'object') walk(v);
  };
  walk((parse(src, { modern: true }) as unknown as { fragment: unknown }).fragment);
  return [...out, ...[...src.matchAll(/label: `[^`]*\$\{kind\}\/\$\{name\}/g)].map((m) => m[0])];
};

describe('page copy says an object\'s kind and name in words, never kind/name (copy-lint media-type-any)', () => {
  it('the rule reads the class it guards', () => {
    expect(kindSlash('<p>Adopt {kind}/{name}</p>')).toHaveLength(1);
    expect(kindSlash('<p>Adopt {kind} {name}</p>')).toEqual([]);
  });
  it('no component joins them with a slash', () => {
    expect(files(SRC).flatMap((f) => kindSlash(readFileSync(f, 'utf8')).map((t) => `${relative(SRC, f)}: ${t}`))).toEqual([]);
  });
});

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
