// RC33: what an Audit log action (io.pacto.action) means is the server's one vocabulary of actions (pkg/auditlog Actions),
// mirrored as lib/generated/actions.json and read through data/actions.ts: the words a row reads it as, what an operation
// of it is called and the kinds of record it makes (an operation, a change outside a plan). This parses every module and component
// under src (the TypeScript compiler; svelte/compiler for a component's scripts and markup expressions) and fails, keyed by
// role, on a second copy of that vocabulary:
//   1. a table of the client's own: an object literal two of whose properties (however many others it holds: a table
//      that copies some actions' words and words the rest its own way is a second vocabulary of all of them) are keyed by
//      a served action and hold that action's served words or noun ({ restart: 'restarted', 'accept-unknown': 'accepted
//      an unknown verdict' }), or a tuple keyed by an action that holds its served words or noun (['restart', 'Restart',
//      ...]); a table of another vocabulary that shares keys but no word (a glossary alias, search synonyms) is no copy;
//   2. a parser of an action's spelling: a startsWith or a ^-anchored regular expression on a prefix several served actions
//      share (a.startsWith('outsidePlan')), where the server already says which kind of record each one makes.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve, relative } from 'node:path';
import ts from 'typescript';
import { codeOf } from './ast.testkit.ts';
import SERVED from '../lib/generated/actions.json' with { type: 'json' };

const SRC = resolve(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);

const ACT = SERVED as Record<string, { words: string; noun?: string }>;
const actions = Object.keys(ACT);
// the served words of an action: its row words and its noun
const served = (a: string) => (Object.hasOwn(ACT, a) ? [ACT[a].words, ACT[a].noun ?? ''].filter(Boolean) : []);
// a prefix several other served actions continue as one spelling (outsidePlan begins four, whether or not it is an action
// itself; 'rejected a backup of' is a sentence after the action rejected, no spelling of a family)
const sharedPrefix = (p: string) => p.length >= 4 && actions.filter((a) => a !== p && a.startsWith(p) && /^[\w-]/.test(a.slice(p.length))).length >= 2;
// copies: whether v is a copy of action a's served words or noun
const copies_ = (a: string, v: string | null): boolean => v != null && served(a).includes(v);
const text = (n: ts.Node | undefined): string | null => (n && (ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n)) ? n.text : null);

export function copies(file: string, src: string): string[] {
  const sf = ts.createSourceFile(file, codeOf(file, src), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const out: string[] = [];
  const at = (n: ts.Node) => `${file}:${sf.getLineAndCharacterOfPosition(n.getStart(sf)).line + 1}`;
  const visit = (n: ts.Node) => {
    if (ts.isObjectLiteralExpression(n)) {
      const copied = n.properties.filter((p) => ts.isPropertyAssignment(p) && (ts.isIdentifier(p.name) || ts.isStringLiteral(p.name)) && copies_(p.name.text, text(p.initializer)));
      if (copied.length >= 2) out.push(`${at(n)}: a table of the client's own words for the actions ${copied.map((p) => (p.name as ts.Identifier).text).join(', ')}`);
    }
    // the same words as tuples keyed by an action: ['restart', 'Restart', ...]
    if (ts.isArrayLiteralExpression(n) && n.elements.length >= 2) {
      const a = text(n.elements[0]);
      if (a != null && n.elements.slice(1).some((e) => copies_(a, text(e)))) out.push(`${at(n)}: a tuple of the client's own words for the action ${a}`);
    }
    if (ts.isCallExpression(n) && ts.isPropertyAccessExpression(n.expression) && n.expression.name.text === 'startsWith') {
      const p = text(n.arguments[0]);
      if (p != null && sharedPrefix(p)) out.push(`${at(n)}: a parser of the actions' spelling (startsWith '${p}')`);
    }
    if (ts.isRegularExpressionLiteral(n)) {
      const p = n.text.match(/^\/\^([A-Za-z-]+)/)?.[1];
      if (p && sharedPrefix(p)) out.push(`${at(n)}: a parser of the actions' spelling (${n.text})`);
    }
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return out;
}

it('RC33: no module or component keeps a copy of the server\'s vocabulary of actions', () => {
  expect(actions.length, 'the served vocabulary of actions (actions.json)').toBeGreaterThan(0);
  const found = walk(SRC).filter(isSrc).flatMap((f) => copies(relative(SRC, f), readFileSync(f, 'utf8')));
  expect(found).toEqual([]);
}, 120_000);

it('RC33: the rule finds a table and a parser of the actions\' spelling', () => {
  expect(copies('x.ts', "const PAST = { restart: 'restarted', 'rotate-secret': 'rotated the secret of', other: 'x' };")).toHaveLength(1);
  expect(copies('x.ts', "const OPS = { restart: 'Restart', pause: 'Freeze' };")).toHaveLength(1);
  expect(copies('x.ts', "const o = (a: string) => a.startsWith('outsidePlan') || /^outsidePlan/.test(a);")).toHaveLength(2);
  expect(copies('x.ts', "const ok = { approved: 'approve', restart: 'Say why it restarts' }; a.startsWith('outsidePlanApplied');")).toEqual([]);
  expect(copies('x.ts', "const alias = { pause: 'freeze', held: 'wait', rung: 'step', hold: 'waiting' };")).toEqual([]);
  // root-cause debt 3: a mixed table (the pre-fix ViewPerson VERB) and tuples (the pre-fix DAY2), whatever their share of copies
  expect(copies('x.ts', "const VERB = { approve: 'approved', reject: 'rejected', 'accept-unknown': 'accepted an unknown verdict', hold: 'held', cancel: 'withdrew', undo: 'undid', publish: 'published', confirm: 'confirmed' };")).toHaveLength(1);
  expect(copies('x.ts', "const DAY2 = [['restart', 'Restart', 'It rolls the pods'], ['pause', 'Freeze', 'It waits']];")).toHaveLength(2);
});
