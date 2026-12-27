// R15-fields: the vulnerability gate's verdict and whether an environment is production are the server's (pkg/delivery
// VulnerabilityVerdict, the promotion gate's own rule; fleet.ProductionEnvironment, the one production predicate), served
// on the answers the pages read (fleet affected's gates and items' production, the environments answer's
// environmentTiers). A client that ranks severities decides a gate on its own copy of the rule; one that tests an
// environment's name for "prod" decides production on its own copy of the predicate, and both drift from what a promote
// gets (/prod/ called preprod production; the gate's installation severity was never read). This walks every module and
// component (scripts and template expressions) and fails:
// - a severity rank: indexOf/findIndex/lastIndexOf over a list of severity words (critical, high, medium, low), or an
//   object that maps severity words to numbers;
// - a production test on a name: a regex holding "prod" that tests (.test, .exec, .match, .search), a string search
//   (includes, startsWith, endsWith, indexOf, lastIndexOf, search, match) for a text holding "prod", or a value compared
//   with 'prod'/'production' (===, !==, ==, !=, a switch case, a list of them searched): a served tier is read through
//   the server's state words (is('environment.tier', tier, 'production')), never compared here.
// RULES_SRC points it at another checkout (the pre-fix tree) to show it fails there.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

const SRC = process.env.RULES_SRC ? resolve(process.env.RULES_SRC) : resolve(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });

const SEVS = new Set(['critical', 'high', 'medium', 'low']);
const PROD = /prod/i;
const TESTS = new Set(['test', 'exec', 'match', 'search']);
const FINDS = new Set(['includes', 'startsWith', 'endsWith', 'indexOf', 'lastIndexOf', 'search', 'match']);
const RANKS = new Set(['indexOf', 'findIndex', 'lastIndexOf']);
// a production word a value is compared with: prod, production (any case)
const PRODWORD = /^prod(uction)?$/i;
const EQ = new Set([ts.SyntaxKind.EqualsEqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsEqualsToken, ts.SyntaxKind.EqualsEqualsToken, ts.SyntaxKind.ExclamationEqualsToken]);
const bare = (e: ts.Expression): ts.Expression => {
  while (ts.isParenthesizedExpression(e) || ts.isNonNullExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e)) e = e.expression;
  return e;
};
const text = (e: ts.Node | undefined): string | undefined => (e && (ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e)) ? e.text : undefined);
const sevList = (e: ts.Expression | undefined): boolean => {
  const a = e && bare(e);
  return !!a && ts.isArrayLiteralExpression(a) && a.elements.filter((x) => SEVS.has(text(x) ?? '')).length >= 3;
};

export function offenders(rel: string, code: string): string[] {
  const sf = ts.createSourceFile(rel, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const bad: string[] = [];
  const at = (n: ts.Node, what: string) => `${rel}:${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1} ${what}: ${n.getText(sf).slice(0, 90)}`;
  // the names bound to a list of severity words in this file
  const lists = new Set<string>();
  const bind = (n: ts.Node) => { if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && sevList(n.initializer)) lists.add(n.name.text); ts.forEachChild(n, bind); };
  bind(sf);
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression)) {
      const m = n.expression.name.text, on = bare(n.expression.expression), arg = n.arguments[0];
      if (RANKS.has(m) && (sevList(on) || (ts.isIdentifier(on) && lists.has(on.text)))) bad.push(at(n, 'ranks severities'));
      if (TESTS.has(m) && ts.isRegularExpressionLiteral(on) && PROD.test(on.text)) bad.push(at(n, 'tests a name for prod'));
      if (FINDS.has(m) && arg && (PROD.test(text(arg) ?? '') || (ts.isRegularExpressionLiteral(arg) && PROD.test(arg.text)))) bad.push(at(n, 'tests a name for prod'));
      // ['prod', 'production'].includes(env): a list of production words searched for a value
      const list = bare(n.expression.expression);
      if (FINDS.has(m) && ts.isArrayLiteralExpression(list) && list.elements.some((x) => PRODWORD.test(text(x) ?? ''))) bad.push(at(n, 'compares a name with prod'));
    }
    // env === 'production', tier !== 'prod': a value compared with a production word
    if (ts.isBinaryExpression(n) && EQ.has(n.operatorToken.kind) && (PRODWORD.test(text(bare(n.left)) ?? '') || PRODWORD.test(text(bare(n.right)) ?? ''))) bad.push(at(n, 'compares a name with prod'));
    // switch (env) { case 'prod': ... }
    if (ts.isCaseClause(n) && PRODWORD.test(text(bare(n.expression)) ?? '')) bad.push(at(n.expression, 'compares a name with prod'));
    if (ts.isObjectLiteralExpression(n)) {
      const ranked = n.properties.filter((p) => ts.isPropertyAssignment(p) && SEVS.has((ts.isIdentifier(p.name) || ts.isStringLiteral(p.name) ? p.name.text : '')) && ts.isNumericLiteral(bare(p.initializer)));
      if (ranked.length >= 3) bad.push(at(n, 'ranks severities'));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

// a component's scripts and every template expression, as one TypeScript text (as acting.when.arch.test.ts reads them)
function codeOf(file: string, src: string): string {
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

it('no client ranks severities or tests an environment name for prod: the gate verdict and production are served (R15-fields)', () => {
  const files = walk(join(SRC, 'app')).filter((p) => /\.(ts|svelte)$/.test(p) && !/\.(test|testkit|typetest)\.ts$/.test(p) && !p.endsWith('.d.ts'));
  const bad = files.flatMap((f) => offenders(relative(SRC, f), codeOf(f, readFileSync(f, 'utf8'))));
  expect(bad, 'render the served verdict (fleet affected gates[]) and the served production flag (the production flag of a fleet affected item, environmentTiers)').toEqual([]);
}, 120_000);

it('the detector catches each shape of the class, whatever the names', () => {
  const n = (code: string) => offenders('probe.ts', code).length;
  // the pre-fix client gate (data/api/vulns.ts) and production test (isProd)
  expect(n("const SEV = ['critical', 'high', 'medium', 'low']; const atLeast = (s, min) => SEV.indexOf(s) <= SEV.indexOf(min);")).toBe(2);
  expect(n("export const isProd = (env) => /prod/i.test(env ?? '');")).toBe(1);
  expect(n("const rank = (x) => (/prod/.test(x.env ?? '') ? 0 : 1);")).toBe(1);
  expect(n("const p = env.includes('prod') || env.startsWith('production') || env.match(/^prod/);")).toBe(3);
  expect(n("const order = (['critical', 'high', 'medium', 'low'] as const).findIndex((s) => s === x);")).toBe(1);
  expect(n('const R = { critical: 4, high: 3, medium: 2, low: 1 };')).toBe(1);
  // plain equality of a name or a tier with a production word, in any of its forms
  expect(n("const p = (at || env) === 'production' || tiers[e] === 'prod' || x !== 'PROD' || 'prod' == y;")).toBe(4);
  expect(n("switch (env) { case 'production': break; case 'staging': break; }")).toBe(1);
  expect(n("const p = ['prod', 'production'].includes(env);")).toBe(1);
  // a display order, a served tier and a rewrite of a name are no rule
  expect(n("const SEV = ['critical', 'high', 'medium', 'low']; const c = SEV.filter((k) => open[k]);")).toBe(0);
  expect(n("const s = n.replace(/^production \\((.*)\\)$/, 'production'); const d = env ?? 'production';")).toBe(0);
});

it('prodEnv reads production from the served state words: a name production goes by, else the served tier (R15-fields)', async () => {
  const { prodEnv } = await import('../data/states.ts');
  expect([prodEnv('production'), prodEnv('prod'), prodEnv('preprod'), prodEnv('eu-prod'), prodEnv(undefined)]).toEqual([true, true, false, false, false]);
  // eu-prod is production by the server's predicate, which it serves as the tier; preprod is a test tier
  const tiers = { 'eu-prod': 'prod', preprod: 'test' };
  expect([prodEnv('eu-prod', tiers), prodEnv('preprod', tiers), prodEnv('live', null)]).toEqual([true, false, false]);
});
