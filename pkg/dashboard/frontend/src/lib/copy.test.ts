/**
 * Copy rules (#600 P11, D13): the words a reader sees. Kubernetes docs voice with no
 * Oxford comma ("A, B and C"), no rhetorical negatives ("not X, but Y", "What X is not")
 * and never "impossible" or "proves" (only through offerings, planned and checked). It
 * reads the text nodes of every .svelte file (through the Svelte compiler, never a regex
 * over HTML) and the string literals of lib/*.ts (through the TypeScript parser).
 */
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';
import ts from 'typescript';

const SRC = join(process.cwd(), 'src');

const RULES: [string, RegExp][] = [
  ['serial comma', /\b[\w-]+, [\w-]+(?: [\w-]+)?, (?:and|or) \w/],
  ['impossible', /\bimpossible\b/i],
  ['proves', /\bproves?\b/i],
  ['not X, but', /\bnot [^.,;:!?]{1,40}, but\b/i],
  ['What X is not', /\bWhat .{1,40} is not\b/],
];

/** problems names each rule a text breaks. */
function problems(text: string): string[] {
  return RULES.filter(([, re]) => re.test(text)).map(([name]) => name);
}

function walkFiles(dir: string, keep: (name: string) => boolean): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = join(dir, e.name);
    if (e.isDirectory()) return e.name === 'generated' ? [] : walkFiles(full, keep);
    return keep(e.name) ? [full] : [];
  });
}

/** svelteTexts: the text nodes of a component's markup. */
function svelteTexts(source: string): string[] {
  const out: string[] = [];
  const visit = (node: unknown) => {
    if (Array.isArray(node)) { node.forEach(visit); return; }
    if (!node || typeof node !== 'object') return;
    const n = node as { type?: string; data?: string; name?: string };
    if (n.type === 'Text' && n.data?.trim()) out.push(n.data.replace(/\s+/g, ' '));
    // Code and styles are not copy.
    if (n.type === 'RegularElement' && (n.name === 'code' || n.name === 'pre' || n.name === 'style' || n.name === 'script')) return;
    for (const v of Object.values(n)) if (v && typeof v === 'object') visit(v);
  };
  visit(parse(source, { modern: true }).fragment);
  return out;
}

/** tsStrings: the string and template literals of a module. */
function tsStrings(name: string, source: string): string[] {
  const out: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) out.push(n.text);
    else if (ts.isTemplateExpression(n)) out.push([n.head.text, ...n.templateSpans.map((s) => s.literal.text)].join('…'));
    ts.forEachChild(n, visit);
  };
  visit(ts.createSourceFile(name, source, ts.ScriptTarget.Latest, true));
  return out;
}

describe('copy', () => {
  const svelte = walkFiles(SRC, (n) => n.endsWith('.svelte'));
  // every TypeScript module, the app's data layer as well as lib/
  const lib = walkFiles(SRC, (n) => n.endsWith('.ts') && !/\.(test|typetest)\.ts$/.test(n));

  it('scans the components and the modules', () => {
    expect(svelte.length).toBeGreaterThan(100);
    expect(lib.length).toBeGreaterThan(50);
  });

  it('keeps every visible text and lib string within the copy rules', () => {
    const found = [
      ...svelte.flatMap((f) => svelteTexts(readFileSync(f, 'utf8')).map((t) => [relative(SRC, f), t] as const)),
      ...lib.flatMap((f) => tsStrings(f, readFileSync(f, 'utf8')).map((t) => [relative(SRC, f), t] as const)),
    ].flatMap(([rel, t]) => problems(t).map((p) => `${rel}: ${p}: ${t.trim().slice(0, 120)}`));
    expect(found).toEqual([]);
  }, 60_000); // it parses every component and lib module

  it('catches each rule and lets plain copy through', () => {
    expect(problems('Owners, domains, and offerings')).toEqual(['serial comma']);
    expect(problems('Pass, warn, or fail')).toEqual(['serial comma']);
    expect(problems('Owners, domains and offerings')).toEqual([]);
    expect(problems('This is impossible')).toEqual(['impossible']);
    expect(problems('The record proves it')).toEqual(['proves']);
    expect(problems('It is not a catalog, but a layer')).toEqual(['not X, but']);
    expect(problems('What Pacto is not')).toEqual(['What X is not']);
    expect(problems('Only through offerings, planned and checked.')).toEqual([]);
  });
});
