// R15-09 (RC05): every field of an editable form takes its error from the one validator. The rule is keyed by role, read
// from the markup, never by a component's name:
// - an editable form is a region a person fills to change something: an element that registers the one validation result
//   (use:form) or the dirty-form guard (use:guarded), or a <fieldset> that groups such fields; a <form> that writes
//   registers use:form already (forms.lint.test.ts), so one that does not is a jump or compare box; a search
//   (role="search", <search>, an input of type search or role searchbox/combobox) changes nothing and is no such form;
// - a field is a control in such a region that takes a value (never one always disabled): a select, a textarea or an input
//   other than hidden, button, submit, radio or checkbox (a choice among given options states its validity on its group);
// - each field states its invalidity from the one result and from nothing else: aria-invalid={<result>.invalid(<field>)},
//   or data-field inside use:form, which sets aria-invalid from that result (kit/validation.ts form).
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));

type Attr = { type: string; name: string; value?: unknown; expression?: { type: string; callee?: { type: string; property?: { name?: string } } } };
type Node = { type: string; name?: string; attributes?: Attr[]; start: number; [k: string]: unknown };
const attr = (n: Node, name: string) => n.attributes?.find((a) => a.type === 'Attribute' && a.name === name);
const staticOf = (a?: Attr) => (Array.isArray(a?.value) && a.value.length === 1 && (a.value[0] as { type: string }).type === 'Text' ? (a.value[0] as { data: string }).data : undefined);
const uses = (n: Node, d: string) => !!n.attributes?.some((a) => a.type === 'UseDirective' && a.name === d);
// aria-invalid={x.invalid(...)}: the one validator's verdict at a field
const fromValidator = (a: Attr) => {
  const v = a.value as { type?: string; expression?: Attr['expression'] } | unknown[];
  let e = Array.isArray(v) ? (v.length === 1 ? (v[0] as { expression?: Attr['expression'] }).expression : undefined) : (v as { expression?: Attr['expression'] }).expression;
  if (e?.type === 'ChainExpression') e = (e as unknown as { expression: Attr['expression'] }).expression; // result?.invalid(...)
  return e?.type === 'CallExpression' && e.callee?.type === 'MemberExpression' && e.callee.property?.name === 'invalid';
};
const isSearch = (n: Node) => n.name === 'search' || staticOf(attr(n, 'role')) === 'search';
const SKIP_INPUTS = new Set(['hidden', 'button', 'submit', 'radio', 'checkbox', 'search', 'reset', 'image']);
const isField = (n: Node) => {
  if (n.type !== 'RegularElement' || !/^(input|select|textarea)$/.test(n.name ?? '')) return false;
  const role = staticOf(attr(n, 'role'));
  if (role === 'searchbox' || role === 'combobox') return false;
  if (attr(n, 'disabled')?.value === true) return false; // always disabled: it takes no value
  return n.name !== 'input' || !SKIP_INPUTS.has(staticOf(attr(n, 'type')) ?? 'text');
};
const isRegion = (n: Node) => n.type === 'RegularElement' && (uses(n, 'form') || uses(n, 'guarded') || n.name === 'fieldset');

const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));
const line = (src: string, at: number) => src.slice(0, at).split('\n').length;

function findings() {
  const unbound: string[] = [];
  let fields = 0;
  for (const f of files) {
    const ast = parse(f.src, { modern: true }) as unknown as { fragment: Node };
    const visit = (n: unknown, ctx: { region: boolean; form: boolean; search: boolean }) => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) { for (const x of n) visit(x, ctx); return; }
      const node = n as Node;
      let c = ctx;
      if (node.type === 'RegularElement' || node.type === 'SvelteElement') {
        c = { region: ctx.region || isRegion(node), form: ctx.form || uses(node, 'form'), search: ctx.search || isSearch(node) };
        const inv = attr(node, 'aria-invalid');
        if (isField(node) && c.region && !c.search) {
          fields++;
          const bound = (inv && fromValidator(inv)) || (c.form && !!attr(node, 'data-field'));
          if (!bound) unbound.push(`${f.rel}:${line(f.src, node.start)} <${node.name}${staticOf(attr(node, 'type')) ? ` type=${staticOf(attr(node, 'type'))}` : ''}> takes no error from the validator`);
        }
      }
      for (const k of Object.keys(node)) if (k !== 'attributes' && k !== 'parent' && k !== 'metadata') visit(node[k], c);
    };
    visit(ast.fragment, { region: false, form: false, search: false });
  }
  return { unbound, fields };
}

it('every field of an editable form takes its error from the one validator (R15-09)', () => {
  const { unbound, fields } = findings();
  expect(fields, 'the detector sees the form fields').toBeGreaterThan(20);
  expect(unbound, 'give each field aria-invalid={<result>.invalid(<field>)}, or data-field inside use:form').toEqual([]);
});

it('the detector reads the roles, never the names', () => {
  const probe = (src: string) => { const ast = parse(src, { modern: true }) as unknown as { fragment: Node }; return ast.fragment; };
  // a field in a fieldset with no error source is caught, whatever the component is called
  expect(JSON.stringify(probe('<fieldset><input bind:value={x}></fieldset>'))).toContain('"name":"fieldset"');
  const f = probe('<div role="search"><form><input bind:value={q}></form></div>');
  expect(isSearch((f as unknown as { nodes: Node[] }).nodes[0])).toBe(true);
});

// The verdict detector (verdicts.testkit.ts): a verdict site is the failing slot of a rule tuple, an aria-invalid, a use:form
// result or a validation()/formResult() call; see the test kit for how it follows each one.
import { verdictHits, allSrc, SRCDIR } from './verdicts.testkit.ts';

it('no form computes a verdict of its own: no regex, range or length decides a field (R15-forms)', () => {
  const { hits, sites } = verdictHits(allSrc(SRCDIR).map((p) => ({ path: p, src: readFileSync(p, 'utf8') })));
  expect(sites, 'the detector sees the verdict sites').toBeGreaterThan(30);
  expect(hits.map((h) => `${h.at} ${h.what} (verdict at ${h.from})`), 'a field is judged by the server rule (FieldCheck shows its answer): delete the client copy').toEqual([]);
}, 120_000);

it('every field verdict is proven to come from the one validator: a FieldCheck, a plan or field-check refusal, or required() (R15-forms)', () => {
  const { unproven, forms } = verdictHits(allSrc(SRCDIR).map((p) => ({ path: p, src: readFileSync(p, 'utf8') })));
  expect(forms.length, 'the detector sees the editable forms').toBeGreaterThan(8);
  expect(unproven.map((h) => `${h.at} ${h.what}`), 'take the verdict from a FieldCheck (a server rule) or required(); never judge it here').toEqual([]);
}, 120_000);

it('the provenance detector reads roles, never names', () => {
  const KIT = ['kit/fieldCheck.svelte.ts', 'kit/validation.ts', 'kit/keep.ts', 'data/errors.ts', 'data/flows/reads.ts'].map((f) => ({ path: join(SRCDIR, 'app', f), src: readFileSync(join(SRCDIR, 'app', f), 'utf8') }));
  const run = (src: string) => verdictHits([...KIT, { path: join(SRCDIR, 'app', 'views', 'probe.svelte'), src }]).unproven.map((h) => h.what);
  const head = `<script lang="ts">import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; import { validation, required, form } from '../kit/validation.ts'; let x = $state('');`;
  // a FieldCheck under any name, and required(), are proven
  expect(run(`${head} const anyName = new FieldCheck(() => ruleCheck('name', 'cluster', x, 'n')); const v = $derived(validation([...anyName.rules, required('n', x, 'a name')]));</script><div use:form={v}><input aria-invalid={v.invalid('n')}></div>`)).toEqual([]);
  // an equality, a membership or a hand tuple is unproven, whatever it is called
  expect(run(`${head} const held = ['a']; const v = $derived(validation([['n', held.includes(x), 'taken'], ['n', x === 'b', 'no']]));</script><div use:form={v}></div>`)).toEqual(["['n', held.includes(x), 'taken']", "['n', x === 'b', 'no']"]);
  // a map of hand errors made rules is unproven, and so is an aria-invalid read from a flag
  expect(run(`${head} const err: Record<string, string> = {}; const v = $derived(validation(Object.entries(err).map(([k, w]) => [k, true, w])));</script><input aria-invalid={x ? 'true' : undefined}>`)).toHaveLength(2);
  // a FieldCheck's rules mapped into new tuples can carry a verdict of the form's own: unproven; narrowed (filter), proven
  expect(run(`${head} const fc = new FieldCheck(() => ruleCheck('name', 'cluster', x, 'n')); const v = $derived(validation([...fc.rules.map(([f, , w]): [string, unknown, string] => [f, x === 'b', w])]));</script><div use:form={v}></div>`)).toHaveLength(1);
  expect(run(`${head} const fc = new FieldCheck(() => ruleCheck('name', 'cluster', x, 'n')); const v = $derived(validation([...fc.rules.filter((r) => r[0] !== '')]));</script><div use:form={v}><input aria-invalid={fc.invalid('n')}></div>`)).toEqual([]);
  // presence of each of a list of fields (a spread of X.map(cb) whose callback is one required() call) is proven, and so is a
  // rule list a local function returns, made only of required(); a membership hidden in such a list is not
  expect(run(`${head} const keys = ['a', 'b']; const vals: Record<string, string> = {}; const v = $derived(validation([...keys.map((k) => required(k, vals[k], k))]));</script><div use:form={v}></div>`)).toEqual([]);
  expect(run(`${head} const needs = (on: boolean) => [required('n', x, 'a name', on)]; const v = $derived(validation([...needs(true)])); const w = $derived(validation(needs(false)));</script><div use:form={v}></div><div use:form={w}></div>`)).toEqual([]);
  expect(run(`${head} const held = ['a']; const needs = () => [required('n', x, 'a name'), ['n', held.includes(x), 'taken']]; const v = $derived(validation([...needs()]));</script><div use:form={v}></div>`)).toEqual(['...needs()']);
  // a FieldCheck handed in by a prop (typed FieldCheck) is the one validator too
  expect(run(`<script lang="ts">import { FieldCheck } from '../kit/fieldCheck.svelte.ts'; let { check }: { check: FieldCheck } = $props();</script><input aria-invalid={check.invalid('v')}>`)).toEqual([]);
});

// a verdict handed to a child: whatever the prop is called, one the child resolves a FieldCheck's job with (or reads in its
// aria-invalid, a fieldResult(), a validation() rule) carries a verdict, and the parent must hand it a FieldCheck's or a
// plan's answer; a prop the child hands a server call is data, and so is a field's name
it('the provenance detector follows a verdict handed to a child component, by role', () => {
  const KIT = ['kit/fieldCheck.svelte.ts', 'kit/validation.ts', 'kit/keep.ts', 'data/errors.ts', 'data/flows/reads.ts', 'data/blockFlow.svelte.ts'].map((f) => ({ path: join(SRCDIR, 'app', f), src: readFileSync(join(SRCDIR, 'app', f), 'utf8') }));
  const child = { path: join(SRCDIR, 'app', 'views', 'Kid.svelte'), src: `<script lang="ts">import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; let { anyName = null, who = '', label = 'x' }: { anyName?: { code: string; path: string; message: string }[] | null; who?: string; label?: string } = $props(); const g = anyName; const fc = new FieldCheck(() => (g ? () => Promise.resolve(g) : ruleCheck('name', 'team', who, 'v')));</script><input aria-invalid={fc.invalid(label)}>` };
  const run = (parent: string) => verdictHits([...KIT, child, { path: join(SRCDIR, 'app', 'views', 'Dad.svelte'), src: parent }]).unproven.map((h) => h.what);
  const head = `<script lang="ts">import Kid from './Kid.svelte'; import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; import { createBlockFlow } from '../data/blockFlow.svelte.ts'; let v = $state('');`;
  // refusals the parent made itself are a client verdict, whatever the prop is called
  expect(run(`${head} const mine = $derived(v ? [] : [{ code: 'ParameterRequired', path: 'v', message: 'fill it in' }]);</script><Kid anyName={mine} />`)).toEqual(['Kid anyName={mine}']);
  // a FieldCheck's refusals, or the refusals of the plan the submit plans with, are the server's
  expect(run(`${head} const fc = new FieldCheck(() => ruleCheck('name', 'team', v, 'v'));</script><Kid anyName={fc.refusals} />`)).toEqual([]);
  expect(run(`${head} const flow = createBlockFlow(() => []); const errs = $derived(flow.errs);</script><Kid anyName={[...errs.map((e) => e)]} />`)).toEqual([]);
  // a value the child hands the server (who) and a field's name (label) carry no verdict
  expect(run(`${head}</script><Kid who={v ? 'a' : 'b'} label={v} />`)).toEqual([]);
});

it('the detector fires on a hand-written rule wherever a verdict is made, never by a name', () => {
  const at = (path: string, src: string) => verdictHits([{ path: join(SRCDIR, 'app', path), src }]).hits.map((h) => h.what);
  const V = "type Rule = [field: string, failing: unknown, why: string]; declare function validation(r: Rule[]): unknown;";
  expect(at('p1.ts', `${V} const ok = (v: string) => /^[a-z]+$/.test(v); export const r = (n: string) => validation([['n', !ok(n), 'Use letters.']]);`)).toEqual(['/^[a-z]+$/']);
  expect(at('p2.ts', `${V} const MIN = 10; export const r = (s: string) => validation([['reason', s.length < MIN, 'Longer.']]);`)).toEqual(['s.length < MIN']);
  expect(at('p3.ts', `${V} const o = { check: (v: string) => (v.length > 63 ? 'Too long.' : '') }; export const r = (n: string) => { const e = o.check(n); return validation([['n', !!e, e]]); };`)).toEqual(['v.length > 63']);
  expect(at('p4.svelte', `<script lang="ts">let x = $state(''); const bad = $derived(new RegExp('^a').test(x));</script><input aria-invalid={bad ? 'true' : undefined}>`)).toEqual(['new RegExp']);
  // a value handed to the rule is data: the regex that made it is no verdict, and neither is a pattern that rewrites a value
  expect(at('p6.ts', `${V} const slug = (v: string) => v.toLowerCase().replace(/[^a-z]+/g, '-'); export const r = (n: string, held: string[]) => validation([['n', held.some((h) => slug(h) === slug(n)), 'taken']]);`)).toEqual([]);
  expect(at('p5.ts', `${V} const name = 'a-b'.replace(/-/g, ''); declare function check(v: string): boolean; export const r = validation([['n', check(name), 'x']]);`)).toEqual([]);
});
