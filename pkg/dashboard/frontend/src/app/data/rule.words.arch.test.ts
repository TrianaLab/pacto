// RC10: what a gate needs (a readiness minimum, a severity and scan age, an error budget, waves, a soak window, its
// approvers) is served as the gate's threshold fields (pkg/facts GateThreshold); its rule is words for a reader. A page
// that reads a figure out of the rule (rule.match(/\d+/), a default where the words name none) is a second, guessing
// source. Two guards hold it: a gate's rule is RuleWords, no string to the compiler (checked below with the real types),
// and this rule, over every module and component (tests too), fails any parse of a value that is a rule: a .rule of any
// record, a name bound to one (an alias, a destructured rule, a parameter called rule) or the words ruleSaid gives out.
import { it, expect } from 'vitest';
import ts from 'typescript';
import { join } from 'node:path';
import { sources, parsed, lineOf, unwrap, SRC } from '../arch.testkit.ts';

// the calls that take a figure or a meaning out of a text, by the text as their receiver or as their argument
const ON_TEXT = new Set(['match', 'matchAll', 'replace', 'replaceAll', 'split', 'search', 'startsWith', 'endsWith', 'includes', 'indexOf', 'lastIndexOf', 'slice', 'substring', 'substr', 'trim', 'at', 'charAt']);
const OF_TEXT = new Set(['test', 'exec']);
const PARSERS = new Set(['Number', 'parseInt', 'parseFloat']);

export function offenders(sf: ts.SourceFile): string[] {
  // the names bound to a rule in this file: a parameter or a destructured property called rule, or a name a rule initialises
  const bound = new Set<string>();
  const isRule = (x: ts.Expression): boolean => {
    const e = unwrap(x);
    if (ts.isPropertyAccessExpression(e)) return e.name.text === 'rule';
    if (ts.isElementAccessExpression(e)) return ts.isStringLiteral(e.argumentExpression) && e.argumentExpression.text === 'rule';
    if (ts.isCallExpression(e)) return ts.isIdentifier(e.expression) && e.expression.text === 'ruleSaid';
    if (ts.isTemplateExpression(e)) return e.templateSpans.some((s) => isRule(s.expression));
    return ts.isIdentifier(e) && bound.has(e.text);
  };
  const bind = (n: ts.BindingName, from?: ts.Expression) => {
    if (ts.isIdentifier(n)) { if (n.text === 'rule' || (from && isRule(from))) bound.add(n.text); return; }
    for (const el of n.elements) if (ts.isBindingElement(el)) {
      const key = el.propertyName && ts.isIdentifier(el.propertyName) ? el.propertyName.text : ts.isIdentifier(el.name) ? el.name.text : '';
      if (key === 'rule' && ts.isIdentifier(el.name)) bound.add(el.name.text); else bind(el.name);
    }
  };
  for (let grew = true; grew;) {
    const before = bound.size;
    const visit = (n: ts.Node) => {
      if (ts.isVariableDeclaration(n)) bind(n.name, n.initializer);
      else if (ts.isParameter(n)) bind(n.name);
      ts.forEachChild(n, visit);
    };
    visit(sf);
    grew = bound.size > before;
  }
  const bad: string[] = [];
  const visit = (n: ts.Node) => {
    if (ts.isCallExpression(n)) {
      const c = n.expression;
      const m = ts.isPropertyAccessExpression(c) ? c.name.text : '';
      if ((ON_TEXT.has(m) && isRule((c as ts.PropertyAccessExpression).expression)) || (OF_TEXT.has(m) && n.arguments.some(isRule))
        || (ts.isIdentifier(c) && PARSERS.has(c.text) && n.arguments.some(isRule))) bad.push(lineOf(sf, n));
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return bad;
}

it('no module or component reads a figure or a meaning out of a gate\'s rule: it reads the served threshold (RC10)', () => {
  const bad = sources().flatMap(({ sf }) => offenders(sf));
  expect(bad, "read the gate's threshold (Gate.threshold, pkg/facts GateThreshold) or its block's values, never its rule's words").toEqual([]);
}, 120_000);

it('the rule sees a rule parsed through a record, an alias, a destructured rule, a parameter, ruleSaid and in markup', () => {
  const hits = (code: string) => offenders(parsed('x.ts', code)).length;
  expect(hits("const n = g.rule.match(/\\d+/); const a = (G?.rule ?? '').matchAll(/team (\\w+)/g);")).toBe(2);
  expect(hits("const rule = g.rule; const n = rule.match(/(\\d+) waves/); const r2 = rule; r2.split(',');")).toBe(2);
  expect(hits("const { rule: words } = g; words.replace(/x/, ''); function f(rule: string) { return rule.includes('a'); }")).toBe(2);
  expect(hits("/at or above (\\w+)/.test(g.rule); Number(g['rule']); ruleSaid(g.rule).match(/x/); `${g.rule}`.split(' ');")).toBe(4);
  expect(hits("const n = g.threshold?.minScore; const w = ruleSaid(g.rule); const ok = ['a'].includes(x);")).toBe(0);
});

// the compiler's half: with the real Gate type, a rule handed to a parser or a regex does not compile, and the threshold does
it('a gate\'s rule is no string to the compiler: a parse of it does not compile, its threshold does', () => {
  const at = join(SRC, 'app', 'data', '__rule_words__.ts');
  const code = [
    "import type { Gate } from './api/delivery.ts';", 'declare const g: Gate;',
    'export const a = g.rule.match(/\\d+/);', 'export const b: string = g.rule;', 'export const c = /x/.test(g.rule);', 'export const d: number | undefined = g.threshold?.minScore;',
  ].join('\n');
  const opts: ts.CompilerOptions = { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ES2022, moduleResolution: ts.ModuleResolutionKind.Bundler, strict: true, noEmit: true, skipLibCheck: true, allowImportingTsExtensions: true, types: [] };
  const host = ts.createCompilerHost(opts);
  const read = host.readFile.bind(host), exists = host.fileExists.bind(host), get = host.getSourceFile.bind(host);
  host.readFile = (f) => (f === at ? code : read(f));
  host.fileExists = (f) => f === at || exists(f);
  host.getSourceFile = (f, v, e, c) => (f === at ? ts.createSourceFile(f, code, v) : get(f, v, e, c));
  const program = ts.createProgram([at], opts, host);
  const errs = ts.getPreEmitDiagnostics(program, program.getSourceFile(at)).filter((d) => d.file?.fileName === at).map((d) => d.file!.getLineAndCharacterOfPosition(d.start!).line + 1);
  expect([...new Set(errs)].sort()).toEqual([3, 4, 5]);
});
