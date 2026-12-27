// RC33: an Audit log record opens by its exact id through the one record link (data/ax/events.ts recordHref: focus=<digest
// or run id>), an object's events by the exact object (objectAuditHref), never by a free-text search: q=payments matched
// every event naming it, and a run's q=<id> opened whatever else contained the text. This parses every module and
// component under src (the TypeScript compiler; svelte/compiler for a component's scripts and markup expressions) and
// judges every expression that builds an Audit log address: an #/audit literal (withQ, a template string, a
// concatenation, URLSearchParams, an attribute written as text) or the router's hrefFor('/audit', ..), its path written in
// place or held in a name. Two rules, keyed by role:
//   1. no Audit log address carries a q key: an object property q, a .set('q')/.append('q') on the params it reads, or a
//      literal q= in its text; a key the reader cannot name counts as one: a spread of anything but an object literal it
//      can follow (the page's own address copied in), or a computed key that is no literal;
//   2. an Audit log address that opens one record (a focus key with a value) is built by recordHref alone, so how a record
//      opens is decided in one place.
// The person's own search box writes q on the page they are on ('#' + home), which builds no Audit log address.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { codeOf } from './ast.testkit.ts';

const SRC = resolve(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);

const text = (n: ts.Node): string | null => (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) ? n.text : ts.isTemplateExpression(n) ? n.head.text : null);
const isAuditText = (n: ts.Node) => /^#\/audit(\?|$)/.test(text(n) ?? '');
// an empty value clears a key, it opens nothing ({ focus: '' })
const isEmpty = (n: ts.Node | undefined) => !!n && ((text(n) === '') || n.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(n) && n.text === 'undefined'));
// a property's key as written; null when no reader can name it (a computed key that is no literal: it may be any key)
const keyText = (p: ts.ObjectLiteralElementLike): string | null => {
  if (!p.name) return '';
  if (ts.isComputedPropertyName(p.name)) return text(p.name.expression);
  return ts.isIdentifier(p.name) || ts.isStringLiteral(p.name) ? p.name.text : '';
};

// links: the Audit log addresses of src that carry key (with a value), each as written, and whether recordHref builds it
function links(file: string, src: string, key: string): { text: string; inRecordHref: boolean }[] {
  const sf = ts.createSourceFile(file, codeOf(file, src), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const decls = new Map<string, ts.Node[]>(), setsKey = new Set<string>(), auditNames = new Set<string>(), auditPaths = new Set<string>();
  // hrefFor('/audit', ..): the router's builder of an Audit log address, the path written in place or held in a name
  const isAuditPath = (n: ts.Node | undefined) => !!n && (/^\/audit(\?|$)/.test(text(n) ?? '') || (ts.isIdentifier(n) && auditPaths.has(n.text)));
  const isAuditCall = (n: ts.Node) => ts.isCallExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'hrefFor' && isAuditPath(n.arguments[0]);
  const kv = new RegExp(`(^|[?&])${key}=(?!&|$)`);
  const index = (n: ts.Node) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer) {
      decls.set(n.name.text, [...(decls.get(n.name.text) ?? []), n.initializer]);
      if (/^\/audit(\?|$)/.test(text(n.initializer) ?? '')) auditPaths.add(n.name.text);
      if (isAuditText(n.initializer) || isAuditCall(n.initializer)) auditNames.add(n.name.text);
    }
    // params.set(key, ..) / params.append(key, ..): a key written on params a link may read
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && /^(set|append)$/.test(n.expression.name.text) && ts.isIdentifier(n.expression.expression) && n.arguments[0] && (text(n.arguments[0]) === key || text(n.arguments[0]) === null) && !isEmpty(n.arguments[1])) setsKey.add(n.expression.expression.text);
    ts.forEachChild(n, index);
  };
  index(sf);
  // literal: an expression that is object literals only (written in place, in parentheses, either side of a condition,
  // or held in a name the reader can follow), so every key it can spread is one the rule reads
  const literal = (n: ts.Expression, depth: number): boolean => {
    if (ts.isObjectLiteralExpression(n)) return true;
    if (ts.isParenthesizedExpression(n)) return literal(n.expression, depth);
    if (ts.isConditionalExpression(n)) return literal(n.whenTrue, depth) && literal(n.whenFalse, depth);
    const ds = ts.isIdentifier(n) && depth < 4 ? decls.get(n.text) ?? [] : [];
    return ds.length > 0 && ds.every((d) => literal(d as ts.Expression, depth + 1));
  };
  const hasKey = (n: ts.Node, depth = 0): boolean => {
    if (ts.isObjectLiteralExpression(n) && n.properties.some((p) => (keyText(p) === key || keyText(p) === null) && !(ts.isPropertyAssignment(p) && isEmpty(p.initializer)))) return true;
    // a spread copies every key of what it spreads: only object literals the reader can follow are known to hold no key
    if (ts.isSpreadAssignment(n) && !literal(n.expression, depth)) return true;
    // a call's own arguments build the address (drill(withQ(..), ..)); what the function it calls does is not this link
    if (ts.isCallExpression(n)) return n.arguments.some((a) => hasKey(a, depth)) || (!ts.isIdentifier(n.expression) && hasKey(n.expression, depth));
    const t = text(n);
    if (t != null && kv.test(t)) return true;
    if (ts.isTemplateExpression(n) && [n.head.text, ...n.templateSpans.map((s) => s.literal.text)].some((x) => new RegExp(`(^|[?&])${key}=`).test(x))) return true;
    if (ts.isIdentifier(n) && depth < 4) { if (setsKey.has(n.text)) return true; if ((decls.get(n.text) ?? []).some((d) => hasKey(d, depth + 1))) return true; }
    let found = false;
    ts.forEachChild(n, (c) => { if (!found && hasKey(c, depth)) found = true; });
    return found;
  };
  // the link an Audit log address starts: climb through the template, concatenation, call or parentheses it is part of
  const linkOf = (n: ts.Node): ts.Node => {
    let cur = n;
    for (;;) {
      const p = cur.parent;
      if (p && (ts.isTemplateSpan(p) || ts.isTemplateExpression(p) || ts.isParenthesizedExpression(p) || (ts.isBinaryExpression(p) && p.operatorToken.kind === ts.SyntaxKind.PlusToken) || (ts.isCallExpression(p) && p.arguments.includes(cur as ts.Expression)))) { cur = p; continue; }
      return cur;
    }
  };
  // inside the declaration of recordHref (const recordHref = .. or function recordHref)
  const inRecordHref = (n: ts.Node) => { for (let p: ts.Node | undefined = n; p; p = p.parent) if ((ts.isVariableDeclaration(p) || ts.isFunctionDeclaration(p)) && p.name && ts.isIdentifier(p.name) && p.name.text === 'recordHref') return true; return false; };
  const out = new Map<string, boolean>();
  const visit = (n: ts.Node) => {
    const base = isAuditText(n) || isAuditCall(n) || (ts.isIdentifier(n) && auditNames.has(n.text) && !(ts.isVariableDeclaration(n.parent) && n.parent.name === n));
    if (base) { const l = linkOf(n); if (hasKey(l)) out.set(l.getText().replace(/\s+/g, ' ').slice(0, 120), inRecordHref(l)); }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return [...out].map(([t, r]) => ({ text: t, inRecordHref: r }));
}
// offenders: the expressions of src that break either rule, as written
export function offenders(file: string, src: string): string[] {
  return [...links(file, src, 'q').map((l) => `free-text q: ${l.text}`), ...links(file, src, 'focus').filter((l) => !l.inRecordHref).map((l) => `a record opened outside recordHref: ${l.text}`)];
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
    "const h = hrefFor('/audit', { q: svc });",
    "function f(rest) { const p = new URLSearchParams(); p.set('q', rest.join(' ')); return hrefFor('/audit', Object.fromEntries(p)); }",
    "const zoom = (e) => withQ('#/audit', { view: 'chain', focus: e.digest });",
    "const h = hrefFor('/audit', { obj: object, focus: o.digest });",
    'const h = `#/audit?focus=${d}`;',
    "const nearest = withQ('#/audit', { focus: n.e.digest, range: '' });",
  ];
  for (const s of bad) expect(offenders('x.ts', s), s).not.toEqual([]);
  expect(offenders('A.svelte', "<a href={withQ('#/audit', { q: svc })}>x</a>"), 'markup').not.toEqual([]);
  // an attribute written as text with expressions inside it is one address, as the browser reads it
  expect(offenders('A.svelte', '<a href="#/audit?q={encodeURIComponent(q)}">x</a>'), 'attribute text').not.toEqual([]);
  expect(offenders('A.svelte', '<a href="#/audit?focus={d}">x</a>'), 'attribute text focus').not.toEqual([]);
  // keys the rule cannot name: a spread copies whatever the object it spreads holds (the page's own address, its q and
  // focus included), and a computed key may be either
  for (const s of [
    "const h = withQ('#/audit', { ...Object.fromEntries(route.query), type });",
    "const h = withQ('#/audit', { ...rest, hp: '' });",
    "const h = hrefFor('/audit', { [k]: v });",
    "const h = hrefFor('/audit', { ['q']: s });",
    "const A = '/audit'; const h = hrefFor(A, { q });",
    "function f(k, v) { const p = new URLSearchParams(); p.set(k, v); return `#/audit?${p}`; }",
  ]) expect(offenders('x.ts', s), s).not.toEqual([]);
  const good = [
    "export const recordHref = (id) => hrefFor('/audit', { focus: id, show: 'all' });",
    "function recordHref(id) { return `#/audit?${new URLSearchParams({ focus: id })}`; }",
    "const h = withQ('#/audit', { focus: '', ap: '' });",
    "const h = hrefFor('/audit', { obj: o, env });",
    "const h = withQ('#' + home, { q: v.trim() });",
    "const h = withQ('#/services', { q: name });",
    "const F = { env: 'prod' }; const h = withQ('#/audit', { ...F, type });",
    "const h = hrefFor('/audit', { ['obj']: o });",
    "const h = '#/audit?' + new URLSearchParams({ type: e.kind, ...(e.object ? { obj: e.object } : {}) }).toString();",
    "const A = (t, h, s) => ({ t, h, ...(s ? { s } : {}), ...rest }); const x = A('Open the audit log', hrefFor('/audit'), 'words');",
  ];
  for (const s of good) expect(offenders('x.ts', s), s).toEqual([]);
});

it('no file builds an Audit log address with a free-text q, and only recordHref opens a record', () => {
  const bad: string[] = [];
  let read = 0;
  for (const f of walk(SRC).filter(isSrc)) {
    read++;
    const rel = relative(SRC, f);
    for (const l of offenders(f, readFileSync(f, 'utf8'))) bad.push(`${rel}: ${l}`);
  }
  expect(read, 'sources read').toBeGreaterThan(400);
  expect(bad, 'link the exact record through recordHref, an object through objectAuditHref, never a free-text q').toEqual([]);
}, 120_000);
