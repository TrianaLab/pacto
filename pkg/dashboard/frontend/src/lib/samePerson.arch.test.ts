// RC46: "is this the same person" has one answer, samePerson (lib/format.ts): case, spaces and the oidc: login prefix
// never tell one person apart. This reads every module and component (its scripts with the TypeScript compiler, its
// markup's expressions with svelte/compiler) and fails every comparison (===, !==, ==, !=) that holds a person's name on
// either side: a value whose name is a role that carries one (who wrote a draft, who is signed in, who signs, a team
// member's identity or email, who published), read bare or through a case or space change. Comparing such a value with
// a literal (a presence check: x.by !== undefined) asks nothing about who it is. samePerson itself compares personKeys,
// which carry no role, so the rule meets nothing there.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

const SRC = resolve(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);
// the roles that hold a person's name (the served draft author, the session user, the signer a person signs as, a team
// member's identity and email, who published a version) and the names the code gives the person signed in
const ROLE = new Set(['author', 'user', 'signsAs', 'identity', 'email', 'by', 'me']);
// what a name is read through and still is that name: a case or space change, a non-null assertion, parentheses
const THROUGH = new Set(['toLowerCase', 'toUpperCase', 'toLocaleLowerCase', 'trim', 'normalize']);
const EQ = new Set([ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken]);

// the role an operand reads, or '' when it reads none
function roleOf(e: ts.Expression): string {
  while (true) {
    if (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAsExpression(e)) e = e.expression;
    else if (ts.isCallExpression(e) && ts.isPropertyAccessExpression(e.expression) && THROUGH.has(e.expression.name.text)) e = e.expression.expression;
    else break;
  }
  const name = ts.isIdentifier(e) ? e.text : ts.isPropertyAccessExpression(e) ? e.name.text : ts.isElementAccessExpression(e) && ts.isStringLiteral(e.argumentExpression) ? e.argumentExpression.text : '';
  return ROLE.has(name) ? name : '';
}
// a literal: the empty string, a word, undefined or null; comparing with one asks whether there is a name, not whose it is
const literal = (e: ts.Expression) => ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e) || ts.isNumericLiteral(e) || e.kind === ts.SyntaxKind.NullKeyword || e.kind === ts.SyntaxKind.TrueKeyword || e.kind === ts.SyntaxKind.FalseKeyword || (ts.isIdentifier(e) && e.text === 'undefined') || ts.isTypeOfExpression(e);
// a node's id or name read beside the role (me.id): a block of the canvas, never a person
const nodeRead = (e: ts.Expression) => ts.isPropertyAccessExpression(e) && ['id', 'name', 'kind'].includes(e.name.text);

// every comparison of a person's name in a piece of code: [line offset, text]
function offences(sf: ts.SourceFile): [number, string][] {
  const out: [number, string][] = [];
  const visit = (n: ts.Node) => {
    if (ts.isBinaryExpression(n) && EQ.has(n.operatorToken.kind) && !literal(n.left) && !literal(n.right) && !nodeRead(n.left) && !nodeRead(n.right) && (roleOf(n.left) || roleOf(n.right)))
      out.push([sf.getLineAndCharacterOfPosition(n.getStart()).line, n.getText()]);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}
const tsOf = (name: string, code: string) => ts.createSourceFile(name, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
// every piece of code a file holds, with where it starts: a module whole; a component's scripts and each comparison its
// markup writes ({#if d.author === me}), sliced from the markup and read by the same compiler
function pieces(file: string, src: string): [number, string][] {
  if (!file.endsWith('.svelte')) return [[0, src]];
  const ast = parse(src, { modern: true });
  const at = (pos: number) => src.slice(0, pos).split('\n').length - 1;
  const out: [number, string][] = [ast.module, ast.instance].filter(Boolean).map((s) => { const c = s!.content as unknown as { start: number; end: number }; return [at(c.start), src.slice(c.start, c.end)]; });
  const seen = (n: unknown): void => {
    if (Array.isArray(n)) { n.forEach(seen); return; }
    if (!n || typeof n !== 'object') return;
    const o = n as { type?: string; start?: number; end?: number };
    if (o.type === 'BinaryExpression' && o.start != null && o.end != null) { out.push([at(o.start), src.slice(o.start, o.end)]); return; }
    for (const [k, v] of Object.entries(o)) if (k !== 'parent' && k !== 'metadata') seen(v);
  };
  seen(ast.fragment);
  return out;
}

export function personComparisons(file: string, src: string): string[] {
  return pieces(file, src).flatMap(([line, code]) => offences(tsOf(file, code)).map(([l, t]) => `${file}:${line + l + 1}: ${t}`));
}

it('the rule meets the comparisons it is about, in a module and in markup', () => {
  // the pre-fix spellings: a draft's author against the session user, the signer case-folded by hand, a member excluded
  expect(personComparisons('a.ts', "const x = (d, me) => d.author === me;\nconst y = (id, me) => id.toLowerCase() === me.toLowerCase();\nconst z = (m, me) => m.identity !== me;")).toHaveLength(3);
  expect(personComparisons('b.svelte', '<script lang="ts">let { d, session } = $props();</script>\n{#if d.author === session.data.user}mine{/if}')).toHaveLength(1);
  // a presence check, a canvas block and a literal word ask nothing about who someone is
  expect(personComparisons('c.ts', "const a = (i) => i.by !== undefined;\nconst b = (x, me) => x.id !== me.id;\nconst c = (by) => by === 'team';")).toEqual([]);
});

it('no code tells a person apart but samePerson', () => {
  const bad: string[] = [];
  let read = 0;
  for (const f of walk(SRC).filter(isSrc)) {
    const rel = relative(SRC, f);
    read++;
    bad.push(...personComparisons(rel, readFileSync(f, 'utf8')));
  }
  expect(read, 'modules and components read').toBeGreaterThan(400);
  expect(bad, 'a person compared by hand: ask samePerson (lib/format.ts), which reads case, spaces and oidc: as one person').toEqual([]);
}, 120_000);
