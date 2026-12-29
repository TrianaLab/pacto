// The first load is the shell that reads (TestFirstLoadBudget in pkg/dashboard): the write path and the flows' server reads
// load with the page or form that uses them. One static import of a small name from a module that imports them (Act's
// CHECKING from kit/fieldCheck, which imports data/flows/reads) put the write path, the entity and delivery reads and the
// draft store in the entry chunk and doubled it. This rule walks the static imports from main.ts and fails a chain that
// reaches either, naming the chain, so the move is to a light module or a lazy import().
import { it, expect } from 'vitest';
import { existsSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import ts from 'typescript';
import { SRC, sources } from './arch.testkit.ts';

const files = new Map(sources((rel) => rel.endsWith('.test.ts')).map(({ rel, sf }) => [rel, sf]));
// found by what their code does, never named: the one write path (the module that declares write(), dry.test.ts: every
// write goes through it) and the flows' server reads (the module that declares planChange, the plan a form checks)
const LATE = [...files].filter(([, sf]) => /\bexport async function write\b|\bexport const planChange\b/.test(sf.text)).map(([rel]) => rel);
const resolveRel = (from: string, spec: string): string | null => {
  const base = resolve(SRC, dirname(from), spec);
  for (const p of [base, `${base}.ts`, `${base}.svelte.ts`, `${base}.svelte`]) if (existsSync(p) && statSync(p).isFile()) return relative(SRC, p);
  return null;
};
// the modules a file loads with it: every import and re-export that is not type-only (import() is lazy and not one)
const staticImports = (rel: string): string[] => {
  const sf = files.get(rel);
  if (!sf) return [];
  return sf.statements.flatMap((s) => {
    if (ts.isImportDeclaration(s)) {
      const c = s.importClause;
      const typeOnly = c && (c.isTypeOnly || (!c.name && c.namedBindings && ts.isNamedImports(c.namedBindings) && c.namedBindings.elements.length > 0 && c.namedBindings.elements.every((e) => e.isTypeOnly)));
      return typeOnly ? [] : [(s.moduleSpecifier as ts.StringLiteral).text];
    }
    if (ts.isExportDeclaration(s) && s.moduleSpecifier && !s.isTypeOnly) return [(s.moduleSpecifier as ts.StringLiteral).text];
    return [];
  }).filter((spec) => spec.startsWith('.')).map((spec) => resolveRel(rel, spec)).filter((r): r is string => !!r);
};

it('the first load never reaches the write path or the flows\' reads (TestFirstLoadBudget)', () => {
  const entry = join('app', 'main.ts');
  const from = new Map<string, string | null>([[entry, null]]);
  for (const q = [entry]; q.length;) { const f = q.shift()!; for (const i of staticImports(f)) if (!from.has(i)) { from.set(i, f); q.push(i); } }
  expect(from.size, 'the walk reads the shell').toBeGreaterThan(20);
  expect(LATE.length, 'the write path and the flows\' reads are found').toBe(2);
  const chains = LATE.filter((t) => from.has(t)).map((t) => { const c: string[] = []; for (let x: string | null = t; x; x = from.get(x)!) c.unshift(x); return c.join(' -> '); });
  expect(chains).toEqual([]);
});
