// R15-fields: an argument the server judges invalid is ArgumentInvalid, and only the server says it: its plan check (the
// block plan, POST /api/field-check, a preview's CheckPreviewable) answers the refusal in its own words, and a page shows
// that answer. A page that writes an ArgumentInvalid refusal itself (an object whose code is ArgumentInvalid, or an
// ApiError carrying it) judges an argument with a rule of its own the CLI and MCP never apply. This fails every module
// and component (tests left out) that builds one.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { sources, parsed, lineOf, unwrap } from '../arch.testkit.ts';

const CODE = 'ArgumentInvalid';
const isCode = (e?: ts.Expression) => { const u = e && unwrap(e); return !!u && (ts.isStringLiteral(u) || ts.isNoSubstitutionTemplateLiteral(u)) && u.text === CODE; };

export function built(sf: ts.SourceFile): string[] {
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isObjectLiteralExpression(n) && n.properties.some((p) => ts.isPropertyAssignment(p) && p.name.getText(sf) === 'code' && isCode(p.initializer))) bad.push(lineOf(sf, n));
    if (ts.isNewExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'ApiError' && n.arguments?.some((a) => isCode(a))) bad.push(lineOf(sf, n));
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no module or component writes an ArgumentInvalid refusal: the server\'s check answers it (R15-fields)', () => {
  const bad = sources((rel) => /\.test\.ts$|testkit|typetest|test-/.test(rel)).flatMap(({ sf }) => built(sf));
  expect(bad, 'send the value to the server check that owns the rule (the plan, POST /api/field-check, the preview) and show its refusal').toEqual([]);
});

it('the rule sees an ArgumentInvalid refusal thrown, returned or carried by an ApiError', () => {
  const hits = (code: string) => built(parsed('x.svelte.ts', code)).length;
  // the pre-fix rule of views/arrives/ServiceBuilder.svelte's Try (R15-fields S8b)
  expect(hits("if (!svc.length) throw plans.map((p) => p.refused).find(Boolean) ?? { code: 'ArgumentInvalid', message: 'Nothing to try: a temporary environment runs new services and service changes. Place a service first.' };")).toBe(1);
  expect(hits("return { code: `ArgumentInvalid`, message: m }; throw new ApiError(422, 'bad', 'ArgumentInvalid');")).toBe(2);
  expect(hits("const r = { code: 'NotFound', message: 'x' }; if (e.code === 'ArgumentInvalid') show(e);")).toBe(0);
});
