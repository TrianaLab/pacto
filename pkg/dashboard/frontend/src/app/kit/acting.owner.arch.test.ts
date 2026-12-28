// The owner class (RC02): every action plan the dashboard shows in a confirm dialog (an ActionPlan: kit/prompts.ts) names
// the team that owns what it changes, because the dialog asks the one permission answer on that owner (acting.ts wantOf):
// a plan that names none is asked of nobody, so a registered action is refused to everyone and an unregistered one is
// confirmed with no permission asked at all (the settings rollback was). This reads every module and component script
// (the TypeScript compiler; svelte/compiler for a component's scripts) and fails every object that is an action plan (it
// holds a title, its plan steps, whether it is signed and its done words) without an owner, or with the empty owner.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';

const SRC = resolve(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);
// the keys every ActionPlan holds (its required fields)
const PLAN = ['title', 'plan', 'signed', 'done'];

function scriptOf(file: string, src: string): string {
  if (!file.endsWith('.svelte')) return src;
  const ast = parse(src, { modern: true });
  return [ast.module, ast.instance].filter(Boolean).map((s) => src.slice((s!.content as unknown as { start: number }).start, (s!.content as unknown as { end: number }).end)).join('\n');
}
const keyOf = (p: ts.ObjectLiteralElementLike): string => (p.name && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) ? p.name.text : '');
// an owner that names nobody: the empty string, written as a literal
const empty = (e: ts.Expression) => (ts.isStringLiteral(e) || ts.isNoSubstitutionTemplateLiteral(e)) && e.text === '';

it('every action plan names the owner its permission is asked of', () => {
  const plans: string[] = [], bad: string[] = [];
  for (const f of walk(join(SRC, 'app')).filter(isSrc)) {
    const rel = relative(SRC, f);
    const sf = ts.createSourceFile(rel, scriptOf(f, readFileSync(f, 'utf8')), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    const visit = (n: ts.Node) => {
      if (ts.isObjectLiteralExpression(n)) {
        const keys = n.properties.map(keyOf);
        if (PLAN.every((k) => keys.includes(k))) {
          const at = `${rel}:${sf.getLineAndCharacterOfPosition(n.getStart()).line + 1}`;
          plans.push(at);
          const owner = n.properties.find((p) => keyOf(p) === 'owner');
          if (!owner || (ts.isPropertyAssignment(owner) && empty(owner.initializer))) bad.push(at);
        }
      }
      ts.forEachChild(n, visit);
    };
    visit(sf);
  }
  // the detector finds the plans it judges: one that found none would pass by reading nothing
  expect(plans.length, 'action plans found').toBeGreaterThan(10);
  expect(bad, 'action plans that name no owner: name the team that owns what each one changes').toEqual([]);
}, 60_000);

// The same class on the one Review and publish (kit/ChangeFlow): its Publish asks the one permission answer of the owner
// it is given, and one given none falls back to its kind's owner, which a service (and every kind the server names no owner
// for) does not have, so the publish is asked of nobody. Every <ChangeFlow> a component draws names that owner: its owner
// prop, or a flow made with an owner (an options object naming owner, createBlockFlow's or a create flow's own).
type SNode = { type?: string; name?: string; attributes?: SAttr[]; [k: string]: unknown };
type SAttr = { type: string; name?: string; value?: true | { type: string; data?: string; expression?: { type: string; name?: string; value?: unknown } } | { type: string; data?: string; expression?: { type: string; name?: string; value?: unknown } }[]; expression?: { type: string; name?: string } };
const svelteNodes = (n: unknown, out: SNode[] = []): SNode[] => {
  if (Array.isArray(n)) { for (const x of n) svelteNodes(x, out); return out; }
  if (!n || typeof n !== 'object') return out;
  const o = n as SNode;
  if (o.type === 'Component') out.push(o);
  for (const [k, v] of Object.entries(o)) if (k !== 'parent' && v && typeof v === 'object') svelteNodes(v, out);
  return out;
};
// an attribute's one expression ({x}, x={x}), or its literal text ('' for x=""); undefined when it is absent
const attrOf = (c: SNode, name: string): { expr?: { type: string; name?: string; value?: unknown }; text?: string } | undefined => {
  const a = c.attributes?.find((x) => x.type === 'Attribute' && x.name === name);
  if (!a) return undefined;
  if (a.value === true) return { text: 'true' };
  const parts = Array.isArray(a.value) ? a.value : a.value ? [a.value] : [];
  if (parts.length === 1 && parts[0].type === 'ExpressionTag') return { expr: parts[0].expression };
  return { text: parts.map((p) => (p.type === 'Text' ? p.data ?? '' : '{}')).join('') };
};
// an owner that names somebody: any expression but the empty literal, or a non-empty text
const names = (v: { expr?: { type: string; value?: unknown }; text?: string } | undefined) => !!v && (v.expr ? !(v.expr.type === 'Literal' && v.expr.value === '') : !!v.text);
// a flow variable made with an owner: const <id> = f(..., { owner: ... }, ...) in the component's script
function flowOwned(sf: ts.SourceFile, id: string): boolean {
  let owned = false;
  const visit = (n: ts.Node) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.name.text === id && n.initializer && ts.isCallExpression(n.initializer))
      owned = n.initializer.arguments.some((a) => ts.isObjectLiteralExpression(a) && a.properties.some((p) => keyOf(p) === 'owner' && !(ts.isPropertyAssignment(p) && empty(p.initializer))));
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return owned;
}

it('every Review and publish (ChangeFlow) is given the owner its permission is asked of', () => {
  const seen: string[] = [], bad: string[] = [];
  for (const f of walk(join(SRC, 'app')).filter((x) => x.endsWith('.svelte'))) {
    const src = readFileSync(f, 'utf8');
    if (!src.includes('<ChangeFlow')) continue;
    const rel = relative(SRC, f), ast = parse(src, { modern: true });
    const sf = ts.createSourceFile(rel, scriptOf(f, src), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    for (const c of svelteNodes(ast.fragment).filter((x) => x.name === 'ChangeFlow')) {
      const at = `${rel}:${src.slice(0, (c as unknown as { start: number }).start).split('\n').length}`;
      seen.push(at);
      if (names(attrOf(c, 'owner'))) continue;
      const fl = attrOf(c, 'flow')?.expr;
      if (fl?.type === 'Identifier' && fl.name && flowOwned(sf, fl.name)) continue;
      bad.push(at);
    }
  }
  expect(seen.length, 'ChangeFlow callers found').toBeGreaterThan(10);
  expect(bad, 'ChangeFlow callers that give it no owner: pass owner, or make the flow with the owner of what it changes').toEqual([]);
}, 60_000);

// The same class on the one removal menu (kit/DelMenu): it asks remove of the owner it is given, and one given none falls
// back to a kind default (a temporary environment's removal read as nobody's, so its own team was refused), and a draft's
// withdrawal asks the one author rule on that owner's object. Every <DelMenu> a component draws names that owner.
it('every removal menu (DelMenu) is given the owner its permission is asked of', () => {
  const seen: string[] = [], bad: string[] = [];
  for (const f of walk(join(SRC, 'app')).filter((x) => x.endsWith('.svelte'))) {
    const src = readFileSync(f, 'utf8');
    if (!src.includes('<DelMenu')) continue;
    const rel = relative(SRC, f), ast = parse(src, { modern: true });
    for (const c of svelteNodes(ast.fragment).filter((x) => x.name === 'DelMenu')) {
      const at = `${rel}:${src.slice(0, (c as unknown as { start: number }).start).split('\n').length}`;
      seen.push(at);
      if (!names(attrOf(c, 'owner'))) bad.push(at);
    }
  }
  expect(seen.length, 'DelMenu callers found').toBeGreaterThan(5);
  expect(bad, 'DelMenu callers that give it no owner: pass the owner of what each removal takes away').toEqual([]);
}, 60_000);

// The owner read back from a reference (R13-01): ownWant answers the object a new thing becomes (ref mine), never an owner,
// so a page that cast its result and read .owner got undefined, asked its permission of nobody and refused every new
// service's start (the builder drew no From scratch). No source reads a property off an ownWant(...) result: a page that
// needs the team itself reads mineTeam().
it('no page reads an owner back off a permission reference (ownWant)', () => {
  const bad: string[] = [];
  let calls = 0;
  // every ownWant( call in a script or in markup, with its balanced arguments, then what follows it: a property read
  // (.owner, ['owner']), directly or through a cast closed by the parenthesis that wraps it
  for (const f of walk(join(SRC, 'app')).filter(isSrc)) {
    const src = readFileSync(f, 'utf8').split('\n').map((l) => (/^\s*\/\//.test(l) ? '' : l)).join('\n');
    for (let at = src.indexOf('ownWant('); at >= 0; at = src.indexOf('ownWant(', at + 1)) {
      if (/[\w.]$/.test(src.slice(0, at)) || /export const $/.test(src.slice(Math.max(0, at - 13), at))) continue;
      calls++;
      let d = 0, k = at + 'ownWant'.length;
      for (; k < src.length; k++) { if (src[k] === '(') d++; else if (src[k] === ')' && --d === 0) break; }
      if (/^\s*(as\s[^()]*\)\s*)?[.[]/.test(src.slice(k + 1, k + 120))) bad.push(`${relative(SRC, f)}:${src.slice(0, at).split('\n').length}`);
    }
  }
  expect(calls, 'ownWant calls found').toBeGreaterThan(3);
  expect(bad, 'a property read off ownWant(...): it is a reference; read mineTeam() for the team').toEqual([]);
}, 60_000);
