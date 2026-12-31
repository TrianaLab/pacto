// The architecture tests' one reader of the source (RC06, RC10): every module and component under src, a component's
// scripts and every template expression as one TypeScript text, parsed once. ARCH_SRC points a rule at another checkout
// (the pre-fix tree), so each rule is proven to fail there.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

export const SRC = process.env.ARCH_SRC ? resolve(process.env.ARCH_SRC) : resolve(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });

// codeOf: a component's scripts and every template expression, as one TypeScript text; a module as it is
export function codeOf(file: string, src: string): string {
  if (!file.endsWith('.svelte')) return src;
  const ast = parse(src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
  const parts = [ast.module, ast.instance].filter(Boolean).map((s) => src.slice(s!.content.start, s!.content.end));
  const seen = (n: unknown): void => {
    if (!n || typeof n !== 'object') return;
    type Span = { start: number; end: number };
    const o = n as { type?: string; expression?: Span; test?: Span; declaration?: Span };
    if (o.type === 'ConstTag' && o.declaration) parts.push(`const ${src.slice(o.declaration.start, o.declaration.end)};`);
    else if (o.expression && typeof o.expression.start === 'number') parts.push(`(${src.slice(o.expression.start, o.expression.end)});`);
    if (o.test && typeof o.test.start === 'number') parts.push(`(${src.slice(o.test.start, o.test.end)});`);
    for (const v of Object.values(o)) if (v && typeof v === 'object') Array.isArray(v) ? v.forEach(seen) : seen(v);
  };
  seen(ast.fragment);
  return parts.join('\n');
}

// sources: every module and component under src (tests too, the generated mirror left out), parsed, by path under src
export function sources(skip: (rel: string) => boolean = () => false): { rel: string; sf: ts.SourceFile }[] {
  return walk(SRC).filter((f) => /\.(ts|svelte)$/.test(f) && !f.includes(join('lib', 'generated')))
    .map((f) => ({ f, rel: relative(SRC, f) })).filter(({ rel }) => !skip(rel))
    .map(({ f, rel }) => ({ rel, sf: ts.createSourceFile(rel, codeOf(f, readFileSync(f, 'utf8')), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS) }));
}
export const parsed = (rel: string, code: string) => ts.createSourceFile(rel, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
export const lineOf = (sf: ts.SourceFile, n: ts.Node) => `${sf.fileName}:${sf.getLineAndCharacterOfPosition(n.getStart(sf)).line + 1} ${n.getText(sf).slice(0, 100)}`;
// unwrap: the expression a value is, past parentheses, a non-null mark, a cast and a fallback (x.rule ?? '', (x!.tone as T))
export function unwrap(e: ts.Expression): ts.Expression {
  for (;;) {
    if (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e) || ts.isTypeAssertionExpression(e)) e = e.expression;
    else if (ts.isBinaryExpression(e) && [ts.SyntaxKind.QuestionQuestionToken, ts.SyntaxKind.BarBarToken].includes(e.operatorToken.kind)) e = e.left;
    else return e;
  }
}
// openTags: every opening tag <name ...> in a Svelte source, whole. A tag ends at the first > outside an attribute's
// value: a {...} expression (an arrow's => in an event handler's expression) or a quoted string never ends it, so a scan that
// judges a tag's attributes reads all of them (a <tag[^>]*> regex stopped at the first =>).
export function openTags(src: string, name: string): string[] {
  const out: string[] = [];
  for (const m of src.matchAll(new RegExp(`<(?:${name})\\b`, 'g'))) {
    let depth = 0, q = '', i = m.index! + m[0].length;
    for (; i < src.length; i++) {
      const c = src[i];
      if (q) { if (c === '\\') i++; else if (c === q) q = ''; }
      else if (c === '"' || (depth && (c === "'" || c === '`'))) q = c;
      else if (c === '{') depth++;
      else if (c === '}') depth--;
      else if (c === '>' && !depth) break;
    }
    out.push(src.slice(m.index!, i + 1));
  }
  return out;
}
