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
});
