// R16-11 (RC52): an object's page is addressed by its key, never by the name it shows. Open Stripe on the Home focus card
// wrote #/externals/Stripe (the label) and landed on "External system not found": the system's key is stripe. This parses
// every module and component under src (ast.testkit codeOf) and judges each expression that addresses an entity page,
// keyed by role:
//   1. detailHref(kind, x), kit/kit.ts's one entity-page builder: for a keyed kind (a service, an external system, a domain,
//      a cluster, a source, an offering, a Stage) x never reads a shown label (.label, .title);
//   2. a hand-written entity address ('#/services/' + .., `#/externals/${..}`, href="#/domains/{..}") never interpolates
//      one either;
//   3. an external system's page, whose key (stripe) is never the label it shows (Stripe), is built by detailHref('ext', key)
//      alone: no hand-written '#/externals/' address outside kit/kit.ts.
// The catalog pages (golden paths, interfaces, adapters) are addressed by their name, and a team by teamKey of its name
// (data/api/identity.ts teamHref), so those kinds are not judged. ponytail: a kind the reader cannot name (detailHref(PAGE[k], ..))
// is not judged; write it as a literal or a condition of literals to have it judged.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { codeOf } from './ast.testkit.ts';

const SRC = process.env.R16_SRC ?? resolve(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);

const KEYED = new Set(['svc', 'ext', 'dom', 'cl', 'src', 'off', 'stage']);
const PAGES = /^#\/(services|externals|domains|clusters|sources|offerings|stages|targets|people)\/$/;
// shown: an expression that reads a display field
const shown = (n: ts.Node): boolean => (ts.isPropertyAccessExpression(n) && /^(label|title)$/.test(n.name.text)) || (ts.isIdentifier(n) && n.text === 'label') || !!ts.forEachChild(n, (c) => shown(c) || undefined);
// the kinds a detailHref kind argument names: a literal, or each side of a condition; null when the reader cannot tell
const kinds = (n: ts.Expression): string[] | null => (ts.isStringLiteral(n) ? [n.text] : ts.isParenthesizedExpression(n) ? kinds(n.expression) : ts.isConditionalExpression(n) ? ((a, b) => (a && b ? [...a, ...b] : null))(kinds(n.whenTrue), kinds(n.whenFalse)) : null);
const lead = (n: ts.Node): string | null => (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) ? n.text : ts.isTemplateExpression(n) ? n.head.text : null);

export function entityLinkIssues(file: string, src: string): string[] {
  const sf = ts.createSourceFile(file, codeOf(file, src), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const bad: string[] = [];
  const say = (n: ts.Node, why: string) => bad.push(`${file}: ${n.getText(sf).slice(0, 90)}: ${why}`);
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'detailHref' && n.arguments.length >= 2) {
      const k = kinds(n.arguments[0]);
      if (k?.some((x) => KEYED.has(x)) && shown(n.arguments[1])) say(n, 'an entity page built from the name it shows: build it from its key');
    }
    if (ts.isTemplateExpression(n) && PAGES.test(n.head.text) && n.templateSpans[0] && shown(n.templateSpans[0].expression)) say(n, 'a hand-written entity address from the name it shows: build it with detailHref from its key');
    if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.PlusToken && PAGES.test(lead(n.left) ?? '') && shown(n.right)) say(n, 'a hand-written entity address from the name it shows: build it with detailHref from its key');
    if (!/^app\/kit\/kit\.ts$/.test(file) && /^#\/externals\//.test(lead(n) ?? '') && !ts.isTemplateSpan(n.parent) && !(ts.isBinaryExpression(n.parent) && n.parent.right === n)) say(n, "an external system's address written by hand: build it with detailHref('ext', key)");
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return [...new Set(bad)];
}

// R16-11 (RC52): a link that opens a draft (See the draft, See where it waits) is built by draftHref (data/draftPage.ts), the
// one rule of the page that lists a draft beside what it changes, never a section address written by hand
export const draftLinkIssues = (file: string, src: string): string[] =>
  [...src.matchAll(/<a\b[^>]*\bhref="#\/[^"]*"[^>]*>(?:(?!<\/a>)[\s\S])*?(?:the draft|where it waits)(?:(?!<\/a>)[\s\S])*?<\/a>/g)].map((m) => `${file}: ${m[0].slice(0, 90)}: a draft's link written by hand: build it with draftHref`);
it('every link to a draft is built by draftHref (R16-11, RC52)', () => {
  const bad = walk(SRC).filter((f) => f.endsWith('.svelte')).flatMap((f) => draftLinkIssues(relative(SRC, f), readFileSync(f, 'utf8')));
  expect(bad).toEqual([]);
  expect(draftLinkIssues('x.svelte', `<a class="btn" href="#/build/path/sources">{to ? 'See the draft in Data sources' : 'Back'}</a>`), 'seeded').not.toEqual([]);
  expect(draftLinkIssues('x.svelte', `<a class="btn" href={draftHref({ kind, name })}>See the draft</a>`)).toEqual([]);
});

it('every entity page is addressed by its key, never by the name it shows (R16-11, RC52)', () => {
  const bad = walk(SRC).filter(isSrc).flatMap((f) => entityLinkIssues(relative(SRC, f), readFileSync(f, 'utf8')));
  expect(bad).toEqual([]);
});

it('finds an entity address built from a shown name (seeded)', () => {
  expect(entityLinkIssues('x.ts', "const h = detailHref(e.kind === 'external' ? 'ext' : 'svc', e.label);")).not.toEqual([]);
  expect(entityLinkIssues('x.ts', "const h = detailHref('svc', c.consumer.label);")).not.toEqual([]);
  expect(entityLinkIssues('x.ts', "const h = `#/externals/${encodeURIComponent(ext.label)}/changes`;")).not.toEqual([]);
  expect(entityLinkIssues('x.ts', "const h = '#/services/' + encodeURIComponent(r.label);")).not.toEqual([]);
  expect(entityLinkIssues('x.svelte', '<a href="#/domains/{encodeURIComponent(d.label || d.key)}">x</a>')).not.toEqual([]);
  expect(entityLinkIssues('x.ts', "const svcLink = (v) => (v.external ? `#/externals/${encodeURIComponent(v.name)}` : '');"), 'the Open Stripe link').not.toEqual([]);
  expect(entityLinkIssues('x.ts', "const a = detailHref('ext', ext.key), b = detailHref('team', t.label), c = detailHref('gp', g.label), d = `#/services/${encodeURIComponent(name)}`;"), 'a key, a team and a catalog name pass').toEqual([]);
});
