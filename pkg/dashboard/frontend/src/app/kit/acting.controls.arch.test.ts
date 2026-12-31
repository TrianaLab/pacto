// RC02 (unified audit rounds 9 to 11, R9-05 R10-14 R11-16): every control that changes state renders through the one
// action component (kit/Act.svelte), which cannot draw itself enabled without the one permission answer (acting.ts may /
// actMay) and, when denied, says who can act and offers the working ask (WhoCan). This walks the real code: every
// component's template (svelte/compiler) and every module's functions (the TypeScript compiler), follows each button's
// and link's onclick through the functions it reaches, across imports, and fails a control that reaches the one write
// path (data/write.ts write and send) or the confirm of a data-act dialog (acting.ts confirmAct) without being an Act, or
// an Act whose action is 'local'. A raw data-act control (opened by the acting kit's click handler) fails too: it renders
// through Act's act= form, so it says who can act and the ask, not only a title.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync, existsSync } from 'node:fs';
import { join, dirname, resolve, relative } from 'node:path';
import ts from 'typescript';
import { parse } from 'svelte/compiler';
import { OP_VERB } from '../data/flows/ops.ts';

const SRC = resolve(__dirname, '..', '..');
// the one write path and the one confirm: every state change of the dashboard reaches one of these
const SEEDS = new Set(['app/data/write.ts#write', 'app/data/write.ts#send', 'app/kit/acting.ts#confirmAct']);

type Mod = { rel: string; sf: ts.SourceFile; fns: Map<string, ts.Node>; imports: Map<string, string> };
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const isSrc = (f: string) => /\.(ts|svelte)$/.test(f) && !/\.(test|typetest|spec)\.ts$|\.d\.ts$/.test(f);

// a module's script: a .svelte file's instance and module scripts, or the .ts file itself
function scriptOf(file: string, src: string): { code: string; ast?: ReturnType<typeof parse> } {
  if (!file.endsWith('.svelte')) return { code: src };
  const ast = parse(src, { modern: true });
  const parts = [ast.module, ast.instance].filter(Boolean).map((s) => src.slice((s!.content as unknown as { start: number }).start, (s!.content as unknown as { end: number }).end));
  return { code: parts.join('\n'), ast };
}
function resolveImport(from: string, spec: string): string | null {
  if (!spec.startsWith('.')) return null;
  const p = resolve(dirname(join(SRC, from)), spec);
  for (const c of [p, `${p}.ts`, `${p}/index.ts`]) if (existsSync(c) && statSync(c).isFile()) return relative(SRC, c);
  return null;
}
function load(rel: string, code: string): Mod {
  const sf = ts.createSourceFile(rel, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const fns = new Map<string, ts.Node>(), imports = new Map<string, string>();
  const visit = (n: ts.Node) => {
    if (ts.isImportDeclaration(n) && ts.isStringLiteral(n.moduleSpecifier)) {
      const to = resolveImport(rel, n.moduleSpecifier.text);
      const b = n.importClause?.namedBindings;
      if (to && b && ts.isNamedImports(b)) for (const e of b.elements) imports.set(e.name.text, `${to}#${(e.propertyName ?? e.name).text}`);
    }
    if (ts.isFunctionDeclaration(n) && n.name && n.body) fns.set(n.name.text, n);
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer) fns.set(n.name.text, n.initializer);
    // an object's methods (actions.confirm = ..., { publish() {} }) are reached through their object
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return { rel, sf, fns, imports };
}

const mods = new Map<string, Mod>();
const templates = new Map<string, { src: string; ast: ReturnType<typeof parse> }>();
for (const f of [...walk(join(SRC, 'app')), ...walk(join(SRC, 'lib'))].filter(isSrc)) {
  const rel = relative(SRC, f), src = readFileSync(f, 'utf8');
  const { code, ast } = scriptOf(f, src);
  mods.set(rel, load(rel, code));
  if (ast) templates.set(rel, { src, ast });
}

// refs: what a piece of code names: a bare identifier (called or passed on: 'go'), a member (called or passed on:
// 'flow.publish'), or a dynamic import of the write path
const WRITE_PATH = '\u0000write-path';
function refs(n: ts.Node, out = new Set<string>()): Set<string> {
  if (ts.isPropertyAccessExpression(n) && ts.isIdentifier(n.expression)) out.add(`${n.expression.text}.${n.name.text}`);
  else if (ts.isIdentifier(n)) {
    const p = n.parent;
    const named = p && ((ts.isPropertyAccessExpression(p) && p.name === n) || ((ts.isPropertyAssignment(p) || ts.isMethodDeclaration(p) || ts.isPropertySignature(p)) && p.name === n) || ((ts.isVariableDeclaration(p) || ts.isFunctionDeclaration(p) || ts.isParameter(p) || ts.isBindingElement(p)) && p.name === n));
    if (!named) out.add(n.text);
  }
  if (ts.isCallExpression(n) && n.expression.kind === ts.SyntaxKind.ImportKeyword && n.arguments[0] && ts.isStringLiteral(n.arguments[0]) && /(^|\/)write\.ts$/.test(n.arguments[0].text)) out.add(WRITE_PATH);
  ts.forEachChild(n, (c) => void refs(c, out));
  return out;
}
const fnLike = (d: ts.Node) => ts.isFunctionDeclaration(d) || ts.isArrowFunction(d) || ts.isFunctionExpression(d);
// def: where a name of module m is defined (here, or in the module it is imported from)
function def(m: Mod, id: string): { m: Mod; key: string; node: ts.Node } | null {
  if (m.fns.has(id)) return { m, key: `${m.rel}#${id}`, node: m.fns.get(id)! };
  const to = m.imports.get(id);
  if (!to) return null;
  const [file, name] = to.split('#');
  const t = mods.get(file);
  return t?.fns.has(name) ? { m: t, key: to, node: t.fns.get(name)! } : SEEDS.has(to) ? { m: t ?? m, key: to, node: m.sf } : null;
}
// member: the property prop of what a name holds: an object literal's, or the object a factory call returns
function member(m: Mod, id: string, prop: string): { m: Mod; key: string; node: ts.Node } | null {
  const d = def(m, id);
  if (!d) return null;
  let at: ts.Node | null = null;
  if (ts.isObjectLiteralExpression(d.node)) at = d.node;
  else if (ts.isCallExpression(d.node) && ts.isIdentifier(d.node.expression)) at = def(d.m, d.node.expression.text)?.node ?? null;
  if (!at) return null;
  const f = (n: ts.Node): ts.Node | null => {
    if ((ts.isPropertyAssignment(n) || ts.isMethodDeclaration(n)) && n.name.getText() === prop) return n;
    if (ts.isShorthandPropertyAssignment(n) && n.name.text === prop) return n;
    return ts.forEachChild(n, f) ?? null;
  };
  const p = f(at);
  return p ? { m: d.m, key: `${d.key}.${prop}`, node: p } : null;
}
// writes: the path from a definition to the one write path or confirm, null when it reaches neither
const memo = new Map<string, string[] | null>();
function writes(d: { m: Mod; key: string; node: ts.Node }, seen: Set<string>): string[] | null {
  if (SEEDS.has(d.key)) return [d.key];
  if (memo.has(d.key)) return memo.get(d.key)!;
  if (seen.has(d.key)) return null;
  seen.add(d.key);
  const r = reach(d.m, refs(d.node), seen);
  memo.set(d.key, r ? [d.key, ...r] : null);
  return memo.get(d.key)!;
}
function reach(m: Mod, ids: Set<string>, seen = new Set<string>()): string[] | null {
  if (ids.has(WRITE_PATH)) return ['dynamic import of data/write.ts'];
  for (const id of ids) {
    const [a, b] = id.split('.');
    // a value (state, a flow object) is followed only through the member it is asked for, never by being named
    const d = b ? member(m, a, b) : def(m, a);
    // a member of something only known at run time (a prop: ChangeFlow's flow) writes when a method of that name does
    // wherever Pacto defines one (createBlockFlow's publish)
    if (!d && b && WRITING.has(b) && !def(m, a)) return [`${a}.${b} (${WRITING.get(b)})`];
    if (!d || (!b && !fnLike(d.node) && !SEEDS.has(d.key))) continue;
    const r = writes(d, seen);
    if (r) return r;
  }
  return null;
}
// WRITING: every method name some object or factory of the code defines that reaches the write path (flow.publish)
const WRITING = new Map<string, string>();
for (let pass = 0; pass < 2; pass++) for (const m of mods.values()) {
  const v = (n: ts.Node) => {
    if ((ts.isPropertyAssignment(n) || ts.isMethodDeclaration(n)) && (ts.isIdentifier(n.name) || ts.isStringLiteral(n.name)) && !WRITING.has(n.name.text) && (ts.isMethodDeclaration(n) || fnLike(n.initializer))) {
      const r = reach(m, refs(ts.isMethodDeclaration(n) ? n : n.initializer));
      if (r) WRITING.set(n.name.text, `${m.rel}: ${r.join(' -> ')}`);
    }
    ts.forEachChild(n, v);
  };
  v(m.sf);
}
const exprIds = (code: string) => refs(ts.createSourceFile('x.ts', `(${code})`, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS));

type Node = { type: string; name?: string; start: number; end: number; attributes?: { type: string; name: string; value: unknown }[]; fragment?: { nodes: Node[] }; [k: string]: unknown };
type Control = { rel: string; line: number; tag: string; path: string[] | null; act: boolean; local: boolean; dataAct: boolean };
function attrSrc(src: string, a: { value: unknown }): string | null {
  const v = a.value as { type?: string; expression?: { start: number; end: number } } | { type: string; data?: string }[] | true;
  if (v === true) return null;
  const tag = Array.isArray(v) ? v.find((x) => x.type === 'ExpressionTag') as { expression?: { start: number; end: number } } | undefined : v;
  if (tag?.expression) return src.slice(tag.expression.start, tag.expression.end);
  if (Array.isArray(v)) return JSON.stringify(v.map((x) => x.data ?? '').join(''));
  return null;
}
export function controlsOf(rel: string, src: string, ast: ReturnType<typeof parse>, m: Mod): Control[] {
  const out: Control[] = [];
  const visit = (n: unknown) => {
    if (!n || typeof n !== 'object') return;
    if (Array.isArray(n)) { n.forEach(visit); return; }
    const e = n as Node;
    const at = (k: string) => e.attributes?.find((a) => a.type === 'Attribute' && a.name === k);
    // any element's event handler (a button's or link's click, a form's submit, a toggle's change, a key press)
    const ons = e.type === 'RegularElement' ? (e.attributes ?? []).filter((a) => a.type === 'Attribute' && /^on[a-z]+$/.test(a.name)) : [];
    if (e.type === 'RegularElement' && !['button', 'a'].includes(e.name!)) for (const a of ons) { const p = reach(m, exprIds(attrSrc(src, a) ?? '')); if (p) out.push({ rel, line: src.slice(0, e.start).split('\n').length, tag: `${e.name} ${a.name}`, path: p, act: false, local: false, dataAct: false }); }
    if ((e.type === 'RegularElement' && (e.name === 'button' || e.name === 'a')) || (e.type === 'Component' && e.name === 'Act')) {
      const click = at('onclick'), action = at('action');
      const h = click ? attrSrc(src, click) ?? '' : '';
      const act = e.type === 'Component';
      const local = act && !!action && /^\s*(['"])local\1\s*$/.test(attrSrc(src, action) ?? '');
      out.push({ rel, line: src.slice(0, e.start).split('\n').length, tag: act ? 'Act' : e.name!, path: h ? reach(m, exprIds(h)) : null, act, local, dataAct: !act && !!at('data-act') });
    }
    for (const [k, v] of Object.entries(e)) if (typeof v === 'object' && k !== 'parent') visit(v);
  };
  visit(ast.fragment);
  return out;
}

const all = [...templates].flatMap(([rel, t]) => controlsOf(rel, t.src, t.ast, mods.get(rel)!));
// the action component: the one file the components import as Act, found from the imports and never named here
const actFiles = new Set([...mods.values()].flatMap((m) => m.sf.statements.filter(ts.isImportDeclaration)
  .filter((d) => d.importClause?.name?.text === 'Act' && ts.isStringLiteral(d.moduleSpecifier))
  .map((d) => resolveImport(m.rel, (d.moduleSpecifier as ts.StringLiteral).text)).filter((x): x is string => !!x)));
const actFile = [...actFiles][0];
it('one action component: every import of Act names the same file', () => {
  expect(actFiles.size).toBe(1);
});

it('every control that changes state renders through the one action component (RC02)', () => {
  const bad = all.filter((c) => c.rel !== actFile && ((c.path && (!c.act || c.local)) || c.dataAct))
    .map((c) => `${c.rel}:${c.line} <${c.tag}>${c.dataAct ? ' data-act' : ''}${c.path ? ` reaches ${c.path.join(' -> ')}` : ''}`);
  expect(bad, 'render it as <Act action={...}> (or <Act act={id} owner={...}> for a confirm dialog): it reads may() and draws who can act and the ask').toEqual([]);
});

it('the walk sees the real controls: the write path is reached through imports and local functions', () => {
  // the walk finds Act controls that do write (a migrated control is still seen as a state change)
  expect(all.filter((c) => c.act && c.path).length).toBeGreaterThanOrEqual(5);
  // a seeded component: a raw button whose handler reaches send through a local function, and one through an import
  const src = `<script lang="ts">\n  import { send } from '../data/write.ts';\n  import { publishSet } from '../data/blockSet.ts';\n  function go() { return send('blockPublish', {} as never); }\n  const via = () => publishSet({} as never);\n</script>\n<button onclick={go}>A</button><button onclick={() => via()}>B</button><button onclick={() => (x = 1)}>C</button><Act action="local" onclick={go}>D</Act><button data-act="approve:x">E</button>`;
  const rel = 'app/kit/Seed.svelte';
  const m = load(rel, scriptOf('x.svelte', src).code);
  mods.set(rel, m);
  const cs = controlsOf(rel, src, parse(src, { modern: true }), m);
  expect(cs.map((c) => [c.tag, !!c.path, c.local, c.dataAct])).toEqual([['button', true, false, false], ['button', true, false, false], ['button', false, false, false], ['Act', true, true, false], ['button', false, false, true]]);
});

// ── R11-16 (RC02): one result for every door, and the action an Act asks is the one its handler writes ──
// opsReached: the write operations code reaches, by name: the first string argument of every write/send call on the way
const isSeedCall = (m: Mod, c: ts.CallExpression) => ts.isIdentifier(c.expression) && ['app/data/write.ts#write', 'app/data/write.ts#send'].includes(m.imports.get(c.expression.text) ?? (m.rel === 'app/data/write.ts' ? `app/data/write.ts#${c.expression.text}` : ''));
function opsReached(m: Mod, ids: Set<string>, seen = new Set<string>(), out = new Set<string>(), root?: ts.Node): Set<string> {
  const scan = (mm: Mod, n: ts.Node) => { const v = (x: ts.Node) => { if (ts.isCallExpression(x) && isSeedCall(mm, x) && x.arguments[0] && ts.isStringLiteral(x.arguments[0])) out.add(x.arguments[0].text); ts.forEachChild(x, v); }; v(n); };
  if (root) scan(m, root);
  for (const id of ids) {
    const [a, b] = id.split('.');
    const d = b ? member(m, a, b) : def(m, a);
    if (!d || SEEDS.has(d.key) || seen.has(d.key) || (!b && !fnLike(d.node))) continue;
    seen.add(d.key);
    scan(d.m, d.node);
    opsReached(d.m, refs(d.node), seen, out);
  }
  return out;
}
// opDoor: whether code names an address that opens a write from outside it: a ?op= route (an operation's confirm), or the
// create flow of a named goal (#/build/new?goal=..., cfHref('offer', ...)); a flow's links to its own steps (cfHref(goal,
// step) with the page's own goal) move inside it and open nothing new. Values (a derived href, a table of goals) are followed
// to what they hold; a function is read for what it builds itself, never into the generic helpers it calls (the router's
// redirect of the current address is where the person already is, not a door)
// (R9-05, R10-14) the service builder opened to change or try a service (builderHref: ?edit=1, #/build/service, a preview
// or a route added) is a write flow's door as much as an operation's confirm
const DOOR = /\?op=|#\/build\/new\?goal=|\bcfHref\(\s*['"]|\bbuilderHref\(|#\/build\/service\b|[?&]edit=1\b/;
function opDoor(m: Mod, code: string, seen = new Set<string>()): string {
  if (DOOR.test(code)) return code.match(DOOR)![0];
  const ids = exprIds(code);
  // a table read through one of its members (BUILD_GOALS.source) is that member, never the whole table
  for (const id of [...ids].filter((x) => x.includes('.') || ![...ids].some((y) => y.startsWith(`${x}.`)))) {
    const [a, b] = id.split('.');
    const d = b ? member(m, a, b) : def(m, a);
    if (!d || seen.has(d.key)) continue;
    seen.add(d.key);
    const text = d.node.getText();
    if (fnLike(d.node)) { if (DOOR.test(text)) return `${d.key} (${text.match(DOOR)![0]})`; continue; }
    const r = opDoor(d.m, text, seen);
    if (r) return `${d.key} (${r})`;
  }
  return '';
}
type Door = { rel: string; line: number; why: string };
// INVITES: the words that ask the reader to act on what a link opens (a decision, a review); textOf: an element's own
// words as the markup writes them (its text and the static parts of its expressions)
const INVITES = /^\s*(?:Review|Approve|Reject|Decide|Sign off)\b/;
// WRITES (R16, the behavioural detector's rule 5): a control drawn as a button (a button, a link styled .btn, an Act) worded
// as a write is a door too, and an Act whose action is 'local' answers no permission: a found cluster's Join and a draft's
// Accept were raw buttons, and the connect wizard's Review and publish a local Act, all offered to a view-only person
const WRITES = /^\s*(?:✓\s*)?(?:Review|Approve|Re-approve|Reject|Decide|Sign(?! in| out)|Publish|Accept|Create|New service|Join|Restore|Back up|Request|Declare|Take ownership|Add to draft|Add to a service|Give an agent|Let an agent)\b/;
function textOf(src: string, e: Node): string {
  const parts: string[] = [];
  const v = (n: unknown) => {
    if (!n || typeof n !== 'object') return;
    if (Array.isArray(n)) { n.forEach(v); return; }
    const x = n as Node & { data?: string; expression?: { start: number; end: number } };
    if (x.type === 'Text' && typeof x.data === 'string') parts.push(x.data);
    else if (x.type === 'ExpressionTag' && x.expression) { const t = src.slice(x.expression.start, x.expression.end); const lit = t.match(/^\s*['"`]([^'"`$]*)/); parts.push(lit ? lit[1] : ''); }
    else for (const [k, c] of Object.entries(x)) if (typeof c === 'object' && k !== 'parent' && k !== 'attributes') v(c);
  };
  v(e.fragment);
  return parts.join('').trim();
}
function doorsOf(rel: string, src: string, ast: ReturnType<typeof parse>, m: Mod) {
  const doors: Door[] = [], acts: Door[] = [];
  const visit = (n: unknown) => {
    if (!n || typeof n !== 'object') return;
    if (Array.isArray(n)) { n.forEach(visit); return; }
    const e = n as Node;
    const at = (k: string) => e.attributes?.find((a) => a.type === 'Attribute' && a.name === k);
    const line = src.slice(0, e.start).split('\n').length;
    if (e.type === 'RegularElement' && e.name === 'a') {
      const h = at('href'); const code = h ? attrSrc(src, h) ?? '' : '';
      const d = code ? opDoor(m, code) : '';
      if (d) doors.push({ rel, line, why: d });
      // RC02: a link whose words invite an act (Review, Approve, Reject, Decide, Sign off) is a write's door too, whatever
      // its address: a view-only person is never invited to act, so it reads the one answer through Act like a button
      else if (INVITES.test(textOf(src, e))) doors.push({ rel, line, why: `a link that invites an act: "${textOf(src, e).slice(0, 40)}"` });
    }
    const cls = e.type === 'RegularElement' ? attrSrc(src, at('class') ?? { value: true }) ?? '' : '';
    if (e.type === 'RegularElement' && (e.name === 'button' || (e.name === 'a' && /\bbtn\b/.test(cls))) && WRITES.test(textOf(src, e))) doors.push({ rel, line, why: `a ${e.name} worded as a write: "${textOf(src, e).slice(0, 40)}"` });
    if (e.type === 'Component' && e.name === 'Act' && /^\s*(['"])local\1\s*$/.test(attrSrc(src, at('action') ?? { value: true }) ?? '') && WRITES.test(textOf(src, e))) doors.push({ rel, line, why: `a local Act worded as a write: "${textOf(src, e).slice(0, 40)}"` });
    // (R9-05) a door that is no link: a button's click or a form's submit that navigates into a write flow. A door is a
    // control a person presses (the one action component draws a link or a button); a field's own change (a picker's
    // select or typed name) moves the page the person is on and is judged where it lands, by that page's own Acts
    if (e.type === 'RegularElement' && (e.name === 'button' || e.name === 'form')) for (const a of (e.attributes ?? []).filter((x) => x.type === 'Attribute' && /^on[a-z]+$/.test(x.name))) {
      const code = attrSrc(src, a) ?? '';
      const d = code && /location\.hash\s*=|\bnav\(|\bgo\(/.test(code + (exprIds(code).size ? [...exprIds(code)].map((x) => m.fns.get(x)?.getText() ?? '').join('\n') : '')) ? opDoor(m, code) : '';
      if (d) doors.push({ rel, line, why: `${e.name} ${a.name}: ${d}` });
    }
    if (e.type === 'Component' && e.name === 'Act') {
      const action = at('action'), click = at('onclick'), why = at('why');
      let a = action ? attrSrc(src, action) ?? '' : '';
      // an action held in a variable is read where it is defined
      if (/^\s*\w+\s*$/.test(a) && m.fns.has(a.trim())) a = m.fns.get(a.trim())!.getText();
      const form = /\bact\s*:/.test(a) ? 'act' : /\bop\s*:/.test(a) ? 'op' : /\bverb\s*:/.test(a) ? 'want' : '';
      if (form === 'act' && !/\bref\b/.test(a)) acts.push({ rel, line, why: `a confirm Act with no owner: ${a}` });
      // R13-01 (RC85): a confirm or an operation Act names its object (ref: an ObjRef), whose owner the server reads; it
      // never passes a caller-computed owner, which each page computed its own way (svc?.team ?? '', opOwner, NOBODY)
      if ((form === 'act' || form === 'op') && /\bowner\s*:/.test(a)) acts.push({ rel, line, why: `an ${form} Act passes an owner: name its object as ref` });
      // (R9-05) an Act of any form names its owner: an empty owner, literal or as a fallback (owner: x ?? ''), asks nobody;
      // pass the object's team the server answers, and leave a missing one missing, which kit/acting noOwner answers
      if (form && /\bowner\s*:\s*(?:(['"`])\1|[^,}]*(?:\?\?|\|\|)\s*(['"`])\2)/.test(a)) acts.push({ rel, line, why: `an Act whose owner is empty: ${a}` });
      // a reason of the permission or the object's state comes from the action's answer (off, refused), never a why= override
      if ((form === 'act' || form === 'op') && why) acts.push({ rel, line, why: `why= on an ${form} Act: pass it as the action's off or refused` });
      const ops = click ? opsReached(m, exprIds(attrSrc(src, click) ?? '')) : new Set<string>();
      if (ops.size && form === 'op') { const op = a.match(/\bop\s*:\s*['"](\w+)['"]/)?.[1]; if (op && !ops.has(op)) acts.push({ rel, line, why: `asks ${op} but writes ${[...ops].join(', ')}` }); }
      if (ops.size && form === 'want') {
        const verbs = [...a.matchAll(/['"](publish|edit|own|declare|create|decide|operate|request|grant|remove)['"]/g)].map((x) => x[1]);
        const writes = new Set([...ops].map((o) => OP_VERB[o]).filter(Boolean));
        if (writes.size && !verbs.some((v) => writes.has(v as never))) acts.push({ rel, line, why: `asks ${verbs.join('/') || a} but writes ${[...ops].join(', ')} (${[...writes].join('/')})` });
      }
    }
    for (const [k, v] of Object.entries(e)) if (typeof v === 'object' && k !== 'parent') visit(v);
  };
  visit(ast.fragment);
  return { doors, acts };
}
const doorsAll = [...templates].filter(([rel]) => rel !== actFile).map(([rel, t]) => doorsOf(rel, t.src, t.ast, mods.get(rel)!));

it('R11-16: every link that opens a write (a ?op= route, the create flow) is an Act: one permission result for every door', () => {
  expect(doorsAll.flatMap((d) => d.doors).map((d) => `${d.rel}:${d.line} opens ${d.why}`), 'render it as <Act action={...} href={...}>').toEqual([]);
});
it('R11-16: an Act asks the action its handler writes, of a named owner, and its permission reason is the answer\'s', () => {
  expect(doorsAll.flatMap((d) => d.acts).map((d) => `${d.rel}:${d.line} ${d.why}`)).toEqual([]);
});
it('the door and action checks see real code: a seeded link, a mismatched Act and an owner-less confirm fail', () => {
  const src = `<script lang="ts">\n  import { send } from '../data/write.ts';\n  const go = () => send('blockPreview', {} as never);\n  const h = (s: string) => \`#/stages/\${s}/prod?op=rollback\`;\n  const t = builderHref({ svc: 'x', try: '1' });\n  import { builderHref } from './doors.ts';\n</script>\n<a href={h('x')}>R</a><a href="#/build/new?goal=offer">N</a><a href="#/x">ok</a><a href="#/decisions/x">Approve orders</a><Act action={{ owner: 'p', verb: 'publish' }} onclick={go}>P</Act><Act action={{ op: 'blockPublish', ref: 'service:p' }} onclick={go}>Q</Act><Act action={{ act: 'approve:x' }}>A</Act><Act action={{ op: 'blockPreview', ref: 'service:p' }} why="no" onclick={go}>W</Act><Act action={{ op: 'blockPreview', owner: 'p' }} onclick={go}>O</Act><Act action={{ owner: 'p', verb: 'create' }} onclick={go}>OK</Act><button onclick={() => (location.hash = t)}>T</button><form onsubmit={() => { location.hash = h('y'); }}></form><Act action={{ owner: '', verb: 'create', what: 'x' }} onclick={go}>D</Act><Act action={{ owner: m?.team ?? '', verb: 'create', what: 'x' }} onclick={go}>E</Act><button type="button">Accept</button><a class="btn sm" href="#/build/path/clusters/add">Join x</a><Act action="local" href="#/x">Review and publish</Act><button type="button">Sign out</button>`;
  const rel = 'app/kit/SeedDoor.svelte';
  const m = load(rel, scriptOf('x.svelte', src).code);
  mods.set(rel, m);
  const r = doorsOf(rel, src, parse(src, { modern: true }), m);
  // two links, a link that invites an act (Approve), a button that navigates into the builder, a form that submits into
  // an operation, and (R16) a button, a .btn link and a local Act worded as a write (Sign out is none)
  expect(r.doors.length).toBe(8);
  expect(r.acts.map((a) => a.why.split(':')[0].split(' but')[0])).toEqual(['asks publish', 'asks blockPublish', 'a confirm Act with no owner', 'why= on an op Act', 'an op Act passes an owner', 'an Act whose owner is empty', 'an Act whose owner is empty']);
});

// ── R9-05 (RC02): no control is drawn, hidden or disabled by a permission boolean of its own ──
// A control a person may not use is an Act, which reads the one result and draws who can act and the ask beside it. An
// {#if} on a permission helper (canEdit, isViewOnly, mayChange, mayPublish, viewOnly) around a button, a link or an Act, or
// a raw control disabled by one, hides or disables it with no reason and no ask (the map's Retire and Delete, Create).
const PERM_CALL = /\b(?:canEdit|isViewOnly|mayChange|mayPublish|viewOnly)\s*\(/;
export function permGated(rel: string, src: string, ast: ReturnType<typeof parse>): string[] {
  const out: string[] = [];
  const has = (n: unknown): boolean => {
    if (!n || typeof n !== 'object') return false;
    if (Array.isArray(n)) return n.some(has);
    const e = n as Node;
    if ((e.type === 'RegularElement' && (e.name === 'button' || e.name === 'a')) || (e.type === 'Component' && e.name === 'Act')) return true;
    return Object.entries(e).some(([k, v]) => typeof v === 'object' && k !== 'parent' && has(v));
  };
  const visit = (n: unknown) => {
    if (!n || typeof n !== 'object') return;
    if (Array.isArray(n)) { n.forEach(visit); return; }
    const e = n as Node & { test?: { start: number; end: number }; consequent?: unknown; alternate?: unknown };
    const line = () => src.slice(0, e.start).split('\n').length;
    if (e.type === 'IfBlock' && e.test && PERM_CALL.test(src.slice(e.test.start, e.test.end)) && (has(e.consequent) || has(e.alternate))) out.push(`${rel}:${line()} {#if ${src.slice(e.test.start, e.test.end)}} draws a control`);
    if (e.type === 'RegularElement' && (e.name === 'button' || e.name === 'a')) { const d = e.attributes?.find((a) => a.type === 'Attribute' && a.name === 'disabled'); const t = d ? attrSrc(src, d) ?? '' : ''; if (PERM_CALL.test(t)) out.push(`${rel}:${line()} <${e.name} disabled={${t}}>`); }
    for (const [k, v] of Object.entries(e)) if (typeof v === 'object' && k !== 'parent') visit(v);
  };
  visit(ast.fragment);
  return out;
}
it('R9-05: no control is drawn, hidden or disabled by a permission boolean outside Act', () => {
  expect([...templates].flatMap(([rel, t]) => permGated(rel, t.src, t.ast)), 'render it as <Act action={...}>: it reads the one result and draws the reason and the ask').toEqual([]);
});
it('the permission-gate check sees real markup (seeded)', () => {
  const src = `{#if canEdit(PLATFORM)}<button onclick={go}>Retire</button>{/if}{#if isViewOnly()}<button disabled>Create</button>{:else}<b>x</b>{/if}<button disabled={!mayChange(o)}>A</button>{#if canEdit(o)}<p>text only</p>{/if}{#if open}<button>B</button>{/if}`;
  expect(permGated('app/kit/Seed.svelte', src, parse(src, { modern: true })).length).toBe(3);
});
