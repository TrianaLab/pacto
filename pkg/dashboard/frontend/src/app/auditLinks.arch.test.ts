// RC33: an Audit log record opens by its exact id (data/ax/events.ts recordHref: focus=<digest or run id>), an object's
// events by the exact object (objectAuditHref), never by a free-text search: q=payments matched every event naming it,
// and a run's q=<id> opened whatever else contained the text. This parses every module and component under src (the
// TypeScript compiler; svelte/compiler for a component's scripts and markup expressions) and fails any expression that
// builds a #/audit address with a q key: an object property q, a .set('q')/.append('q') on the params it reads, or a
// literal q= in its text, however it is written (withQ, a template string, a concatenation, URLSearchParams). The
// person's own search box writes q on the page they are on ('#' + home), which names no #/audit literal.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

const SRC = resolve(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);

// codeOf: a module whole; a component's scripts and every expression of its markup, each as a statement
export function codeOf(file: string, src: string): string {
  if (!file.endsWith('.svelte')) return src;
  const ast = parse(src, { modern: true }) as unknown as { module?: { content: { start: number; end: number } }; instance?: { content: { start: number; end: number } }; fragment: unknown };
  const parts = [ast.module, ast.instance].filter(Boolean).map((s) => src.slice(s!.content.start, s!.content.end));
  const exprs: string[] = [];
  const seen = (n: unknown): void => {
    if (Array.isArray(n)) { n.forEach(seen); return; }
    if (!n || typeof n !== 'object') return;
    for (const [k, v] of Object.entries(n)) {
      const x = v as { start?: number; end?: number; type?: string } | null;
      if (k === 'expression' && x && typeof x.start === 'number' && typeof x.end === 'number') exprs.push(`void (${src.slice(x.start, x.end)});`);
      else if (k !== 'parent') seen(v);
    }
  };
  seen(ast.fragment);
  return [...parts, ...exprs].join('\n');
}

const text = (n: ts.Node): string | null => (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) ? n.text : ts.isTemplateExpression(n) ? n.head.text : null);
const isAuditText = (n: ts.Node) => /^#\/audit(\?|$)/.test(text(n) ?? '');
const keyText = (p: ts.ObjectLiteralElementLike) => (p.name && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) ? p.name.text : '');

// offenders: the expressions of src that build #/audit with a q key, as written
export function offenders(file: string, src: string): string[] {
  const sf = ts.createSourceFile(file, codeOf(file, src), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const decls = new Map<string, ts.Node[]>(), setsQ = new Set<string>(), auditNames = new Set<string>();
  const index = (n: ts.Node) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer) {
      decls.set(n.name.text, [...(decls.get(n.name.text) ?? []), n.initializer]);
      if (isAuditText(n.initializer)) auditNames.add(n.name.text);
    }
    // params.set('q', ..) / params.append('q', ..): a q written on params a link may read
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && /^(set|append)$/.test(n.expression.name.text) && ts.isIdentifier(n.expression.expression) && n.arguments[0] && text(n.arguments[0]) === 'q') setsQ.add(n.expression.expression.text);
    ts.forEachChild(n, index);
  };
  index(sf);
  const hasQ = (n: ts.Node, depth = 0): boolean => {
    if (ts.isObjectLiteralExpression(n) && n.properties.some((p) => keyText(p) === 'q')) return true;
    const t = text(n);
    if (t != null && /(^|[?&])q=/.test(t)) return true;
    if (ts.isTemplateExpression(n) && n.templateSpans.some((s) => /(^|[?&])q=/.test(s.literal.text))) return true;
    if (ts.isIdentifier(n) && depth < 4) { if (setsQ.has(n.text)) return true; if ((decls.get(n.text) ?? []).some((d) => hasQ(d, depth + 1))) return true; }
    let found = false;
    ts.forEachChild(n, (c) => { if (!found && hasQ(c, depth)) found = true; });
    return found;
  };
  // the link an #/audit literal starts: climb through the template, concatenation, call or parentheses it is part of
  const linkOf = (n: ts.Node): ts.Node => {
    let cur = n;
    for (;;) {
      const p = cur.parent;
      if (p && (ts.isTemplateSpan(p) || ts.isTemplateExpression(p) || ts.isParenthesizedExpression(p) || (ts.isBinaryExpression(p) && p.operatorToken.kind === ts.SyntaxKind.PlusToken) || (ts.isCallExpression(p) && p.arguments.includes(cur as ts.Expression)))) { cur = p; continue; }
      return cur;
    }
  };
  const lines = new Set<string>();
  const visit = (n: ts.Node) => {
    const base = isAuditText(n) || (ts.isIdentifier(n) && auditNames.has(n.text) && !(ts.isVariableDeclaration(n.parent) && n.parent.name === n));
    if (base) { const l = linkOf(n); if (hasQ(l)) lines.add(l.getText().replace(/\s+/g, ' ').slice(0, 120)); }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return [...lines];
}

it('the rule catches every way of writing a free-text audit link', () => {
  const bad = [
    "const h = withQ('#/audit', { q: svc });",
    'const h = `#/audit?${new URLSearchParams({ q: r.id, show: \'all\' })}`;',
    "const h = '#/audit?' + new URLSearchParams({ obj, q: rev }).toString();",
    "const h = `#/audit?q=${encodeURIComponent(x)}`;",
    "function f(r) { const q = new URLSearchParams({ obj: r.service }); if (r.rev) q.set('q', r.rev); return `#/audit?${q}`; }",
    "const B = '#/audit'; const h = withQ(B, { q: x });",
    "const h = drill(withQ('#/audit', { obj: o, q: match, env }), { label });",
  ];
  for (const s of bad) expect(offenders('x.ts', s), s).not.toEqual([]);
  expect(offenders('A.svelte', "<a href={withQ('#/audit', { q: svc })}>x</a>"), 'markup').not.toEqual([]);
  const good = [
    "const h = withQ('#/audit', { focus: d, show: 'all' });",
    'const h = `#/audit?${new URLSearchParams({ focus: id })}`;',
    "const h = withQ('#' + home, { q: v.trim() });",
    "const h = withQ('#/services', { q: name });",
  ];
  for (const s of good) expect(offenders('x.ts', s), s).toEqual([]);
});

it('no file builds an Audit log address with a free-text q: a record opens by recordHref, an object by objectAuditHref', () => {
  const bad: string[] = [];
  let read = 0;
  for (const f of walk(SRC).filter(isSrc)) {
    read++;
    const rel = relative(SRC, f);
    for (const l of offenders(f, readFileSync(f, 'utf8'))) bad.push(`${rel}: ${l}`);
  }
  expect(read, 'sources read').toBeGreaterThan(400);
  expect(bad, 'an #/audit address with a q key: link the exact record (recordHref) or object (objectAuditHref)').toEqual([]);
}, 120_000);
