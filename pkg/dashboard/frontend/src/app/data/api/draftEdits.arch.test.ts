// The platform map draft edits never judge a value (R15-forms, RC05): each writes what the person did into the draft and
// returns nothing, and the server's field rules (POST /api/field-check) and the platform map plan refuse what is wrong, at
// the field. So no draft edit returns a refusal tuple or tests a regular expression, a bound or a length against a value it
// writes, and no module keeps a refusal type for them. A draft edit is known by its role, in every module of the app
// (data/api, data/delivery.ts, data/builder, data/flows and any other): a function, exported or not, that takes the draft
// (a parameter typed EdDraft) and writes into it. Read with the TypeScript compiler, never a grep of names alone.
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import ts from 'typescript';
import { describe, expect, it } from 'vitest';

const APP = join(__dirname, '..', '..');
const BOUNDS = new Set([ts.SyntaxKind.LessThanToken, ts.SyntaxKind.GreaterThanToken, ts.SyntaxKind.LessThanEqualsToken, ts.SyntaxKind.GreaterThanEqualsToken]);
const TESTS = new Set(['test', 'match', 'exec', 'search', 'matchAll']);

// the root name an expression reads from (x in x.envs[0].name)
const root = (e: ts.Expression): string => (ts.isIdentifier(e) ? e.text : ts.isPropertyAccessExpression(e) || ts.isElementAccessExpression(e) ? root(e.expression) : ts.isCallExpression(e) ? root(e.expression) : ts.isNonNullExpression(e) || ts.isParenthesizedExpression(e) ? root(e.expression) : '');
const MUTATORS = new Set(['push', 'splice', 'unshift', 'pop', 'shift']);
// a draft edit, by its role: a function taking the draft (a parameter typed EdDraft) that writes into it, directly or
// through a name it read out of the draft (const e = x.envs.find(...); e.name = v)
function writes(fn: ts.FunctionLikeDeclaration): boolean {
  const ps = fn.parameters.filter((p) => !!p.type && /\bEdDraft\b/.test(p.type.getText()) && ts.isIdentifier(p.name)).map((p) => (p.name as ts.Identifier).text);
  if (!ps.length) return false;
  const from = new Set(ps);
  let hit = false;
  const visit = (n: ts.Node) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && from.has(root(n.initializer))) from.add(n.name.text);
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken && !ts.isIdentifier(n.left) && from.has(root(n.left))) hit = true;
    if (ts.isDeleteExpression(n) && from.has(root(n.expression))) hit = true;
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && MUTATORS.has(n.expression.name.text) && from.has(root(n.expression.expression))) hit = true;
    ts.forEachChild(n, visit);
  };
  if (fn.body) visit(fn.body);
  return hit;
}

// every judgement inside one draft edit of a module, as "<file> <function>: <what>"; text: the module's source
function judgements(file: string, text = readFileSync(join(APP, file), 'utf8')): string[] {
  const src = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  const out: string[] = [];
  const editors: [string, ts.FunctionLikeDeclaration][] = [];
  // every function of the module, at any depth, exported or not
  const find = (n: ts.Node) => {
    if ((ts.isFunctionDeclaration(n) || ts.isArrowFunction(n) || ts.isFunctionExpression(n) || ts.isMethodDeclaration(n)) && writes(n)) {
      const name = n.name?.getText(src) ?? (ts.isVariableDeclaration(n.parent) || ts.isPropertyAssignment(n.parent) ? n.parent.name.getText(src) : '(anonymous)');
      editors.push([name, n]);
    }
    ts.forEachChild(n, find);
  };
  find(src);
  for (const [name, fn] of editors) {
    const visit = (n: ts.Node) => {
      const at = `${file} ${name}: ${n.getText(src).slice(0, 80)}`;
      if (n.kind === ts.SyntaxKind.RegularExpressionLiteral) out.push(`${at} (a regular expression)`);
      if (ts.isNewExpression(n) && n.expression.getText(src) === 'RegExp') out.push(`${at} (a regular expression)`);
      if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && TESTS.has(n.expression.name.text)) out.push(`${at} (a pattern test)`);
      if (ts.isBinaryExpression(n) && BOUNDS.has(n.operatorToken.kind)) out.push(`${at} (a bound)`);
      // a refusal tuple: an array literal whose first element is a written code, returned
      if (ts.isReturnStatement(n) && n.expression && ts.isArrayLiteralExpression(n.expression) && n.expression.elements[0] && ts.isStringLiteralLike(n.expression.elements[0])) out.push(`${at} (a refusal tuple)`);
      ts.forEachChild(n, visit);
    };
    ts.forEachChild(fn, visit);
  }
  return out;
}

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? sources(join(dir, e.name)) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$|\.testkit\.ts$/.test(e.name) ? [join(dir, e.name)] : []));
}

describe('the platform map draft edits judge no value', () => {
  // every module of the app that names the draft type: the draft edits live wherever a function takes it
  const modules = sources(APP).filter((f) => f.endsWith('.ts') && /\bEdDraft\b/.test(readFileSync(f, 'utf8'))).map((f) => relative(APP, f));
  it('finds the draft edits by role in every module, exported or not (probe)', () => {
    expect(modules, 'the writers of data/delivery.ts, data/builder and data/flows are read too').toEqual(expect.arrayContaining(['data/api/arrives.ts', 'data/delivery.ts']));
    const probe = `import type { EdDraft } from './arrives.ts';
      const inner = (x: EdDraft, v: string) => { if (!/^[a-z]+$/.test(v)) return ['NameInvalid', 'no name']; x.envs.push({ name: v }); };
      export function rename(d: Readonly<EdDraft>, v: string) { const e = d.envs[0]; if (v.length > 63) return; e.name = v; }
      export const reads = (d: EdDraft) => d.envs.length > 1;`;
    const hits = judgements('data/builder/probe.ts', probe);
    expect(hits.some((h) => /inner: .*a regular expression/.test(h)), 'a pattern in a draft edit that is not exported').toBe(true);
    expect(hits.some((h) => /inner: .*a refusal tuple/.test(h)), 'a refusal tuple').toBe(true);
    expect(hits.some((h) => /rename: .*a bound/.test(h)), 'a bound in a draft edit typed Readonly<EdDraft>').toBe(true);
    expect(hits.some((h) => /reads:/.test(h)), 'a function that only reads the draft is no draft edit').toBe(false);
  });
  it('no draft edit tests a pattern, a bound or a length, or returns a refusal', () => {
    expect(modules.flatMap((f) => judgements(f))).toEqual([]);
  }, 60_000);
  it('no module keeps a refusal type for the draft edits', () => {
    const hits = sources(APP).filter((f) => /\bEdErr\b/.test(readFileSync(f, 'utf8'))).map((f) => relative(APP, f));
    expect(hits).toEqual([]);
  }, 60_000);
});
