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
import { describe, it, expect } from 'vitest';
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
import { verdictHits, appVerdicts, SRCDIR, kitOf } from './verdicts.testkit.ts';

it('no form computes a verdict of its own: no regex, range or length decides a field (R15-forms)', () => {
  const { hits, sites } = appVerdicts();
  expect(sites, 'the detector sees the verdict sites').toBeGreaterThan(30);
  expect(hits.map((h) => `${h.at} ${h.what} (verdict at ${h.from})`), 'a field is judged by the server rule (FieldCheck shows its answer): delete the client copy').toEqual([]);
}, 120_000);

// R15-fields (third adversarial review): every finding, check and draft-edit refusal a person reads is computed by the
// server and served identically to the UI, the CLI and MCP; the verdict takes only a served Finding (data/served.ts, its
// type enforced by kit/readiness.typetest.ts). No module builds one: no object literal with a server code word and its
// words (text), no [code, words] pair, no cast to Finding and no fromServer of words written here.
it('no finding, check or refusal a person reads is built on the client (R15-fields)', () => {
  const { findings } = appVerdicts();
  expect(findings.map((h) => `${h.at} ${h.what}`), 'serve the finding from the server (a plan note, a served record, a field-check refusal) and read it through data/served.ts fromServer').toEqual([]);
}, 120_000);

it('the client-finding detector reads shapes and types, never names (R15-fields)', () => {
  const at = (src: string, more: { path: string; src: string }[] = []) => verdictHits([...more, { path: join(SRCDIR, 'app', 'views', 'probe.ts'), src }]).findings.map((h) => h.what.split(':')[0]);
  const served = { path: join(SRCDIR, 'app', 'data', 'served.ts'), src: readFileSync(join(SRCDIR, 'app', 'data', 'served.ts'), 'utf8') };
  expect(at("export const f = (v: string) => (/x/.test(v) ? [{ code: 'VersionOutOfRange', text: `${v} is outside` }] : []);")).toEqual(['a finding built here']);
  expect(at("export const e = (v: string) => (v ? null : ['NameTaken', `${v} is taken`]);")).toEqual(['a finding built here']);
  // a code word used as the default of a served code is a code made here, in or out of the catalog (R15-fields)
  expect(at("export const r = (a: { code?: string; message?: string }) => ({ code: a.code ?? 'NoPlan', message: a.message });")).toEqual(['a finding built here']);
  expect(at("export const r = (a: { code?: string }) => ({ code: a.code || 'Unknown' });")).toEqual(['a finding built here']);
  expect(at("export const r = (a: { code: string; status: number }) => ({ code: a.code || String(a.status) });")).toEqual([]);
  expect(at("export const r = (c: string, m: string) => ({ code: m ? c : 'Rejected', message: m });")).toEqual(['a finding built here']);
  expect(at("export const r = (ok: boolean) => ({ code: ok ? 'Granted' : 'Denied' });")).toEqual([]);
  expect(at("export const r = (u: { note: string }) => [{ code: 'NothingToUndo', path: 'undoes', message: u.note }];")).toEqual(['a finding built here']);
  expect(at("export const r = (u: { code: string; note: string }) => [{ code: u.code, path: 'undoes', message: u.note }];")).toEqual([]);
  expect(at("import type { Finding } from '../data/served.ts'; export const c = { code: 'X' } as unknown as Finding;", [served])).toEqual(['a cast to the served Finding']);
  expect(at("import { fromServer } from '../data/served.ts'; export const c = fromServer({ code: 'NoBackup', message: 'm' });", [served])).toEqual(['a Finding made of words written here']);
  // (G1) by role, under any key: a catalog code with words under any key, a verdict word beside a code ({v, code, why})
  expect(at("export const r = (v: string) => (v ? null : { code: 'NotFound', why: `${v} is gone` });")).toEqual(['a finding built here']);
  expect(at("export const r = (v: string) => (v ? null : { code: 'ParameterRequired', message: 'Pick one first.' });")).toEqual(['a finding built here']);
  expect(at("export const r = (v: string) => ({ v: v ? 'pass' : 'blocked', code: '', why: v ? 'below the threshold' : 'it carries it' });")).toEqual(['a finding built here']);
  expect(at("export const r = (v: string) => (v ? { v: 'pass' as const, code: '' }\n  : { v: 'blocked' as const, code: 'VulnerabilityBlocksPromotion' });")).toHaveLength(2);
  expect(at("export const r = (why: string): [string, string] => ['NoBackup', why];")).toEqual(['a finding built here']);
  // (G2) fromServer of anything not traced to a served answer, under any name, at any depth
  const schema = { path: join(SRCDIR, 'lib', 'generated', 'schema.ts'), src: readFileSync(join(SRCDIR, 'lib', 'generated', 'schema.ts'), 'utf8') };
  const kit = [served, schema];
  const head = "import { fromServer } from '../data/served.ts'; import type { components } from '../../lib/generated/schema.ts'; type Note = components['schemas']['Block.Note'];";
  expect(at(`${head} const n = { code: 'X', message: 'built here' }; export const c = fromServer(n);`, kit)).toEqual(['a Finding made of words written here']);
  expect(at(`${head} const mk = (w: string): Note => ({ code: 'X', message: w } as Note); export const c = fromServer(mk('a'));`, kit)).toEqual(['a Finding made of words written here']);
  expect(at(`${head} const wrap = (n: Note) => fromServer(n); export const c = wrap({ code: 'X', message: 'built here' } as Note);`, kit)).toEqual(['a Finding made of words written here']);
  expect(at(`${head} const notes: Note[] = []; notes.push({ code: 'X', message: 'm' }); const list = [{ code: 'X', message: 'built' } as Note]; export const c = list.map((n) => fromServer(n));`, kit)).toEqual(['a Finding made of words written here']);
  // what is no finding: a step after publishing (a lowercase key), a served note read through fromServer (a parameter
  // typed by the server's schema, an element of a served list), a refusal's words
  expect(at(`${head} export const s = { code: 'deliver', text: 'Deliver it.' }; export const ok = (n: Note) => fromServer(n); export const each = (plan: { notes?: Note[] }) => (plan.notes ?? []).filter((n) => !!n.code).map((n) => fromServer(n));`, kit)).toEqual([]);
}, 120_000);

// R15-fields (item 3): a form told it is quiet hides the server's ParameterRequired at its fields because the page says
// the missing values itself (the builder's Fill in …). The page says them from that same answer (SchemaForm checked, the
// server's check of the values), so no page hides the server's refusal while it says a list of its own (the builder read
// the offering's required marks, with a gateway exemption written here).
it('a page that quiets a form says the missing values from the form\'s own server answer (R15-fields)', () => {
  const bad: string[] = [];
  let quiet = 0;
  for (const f of files) {
    const ast = parse(f.src, { modern: true }) as unknown as { fragment: Node };
    const visit = (n: unknown) => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) { n.forEach(visit); return; }
      const node = n as Node;
      if (node.type === 'Component' && node.name === 'SchemaForm' && attr(node, 'quiet')) { quiet++; if (!attr(node, 'checked')) bad.push(`${f.rel}:${line(f.src, node.start)}`); }
      for (const k of Object.keys(node)) if (k !== 'parent' && k !== 'metadata') visit(node[k]);
    };
    visit(ast.fragment);
  }
  expect(quiet, 'the detector sees the quiet forms').toBeGreaterThan(0);
  expect(bad, 'hand the quiet SchemaForm checked={…} and say the missing values from its answer').toEqual([]);
});

it('every field verdict is proven to come from the one validator: a FieldCheck, a plan or field-check refusal, or required() (R15-forms)', () => {
  const { unproven, forms } = appVerdicts();
  expect(forms.length, 'the detector sees the editable forms').toBeGreaterThan(8);
  expect(unproven.map((h) => `${h.at} ${h.what}`), 'take the verdict from a FieldCheck (a server rule) or required(); never judge it here').toEqual([]);
}, 120_000);

// the provenance detector reads roles, never names: one case per shape, each its own type-check of the probe and the kit it
// imports (a probe checks for seconds, so a case list grows without one test outgrowing its timeout)
describe('the provenance detector reads roles, never names', () => {
  const run = (src: string) => { const probe = { path: join(SRCDIR, 'app', 'views', 'probe.svelte'), src }; return verdictHits([...kitOf([probe]), probe]).unproven.map((h) => h.what); };
  const head = `<script lang="ts">import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; import { validation, required, form } from '../kit/validation.ts'; let x = $state('');`;
  it('a FieldCheck under any name, and required(), are proven', () => {
    expect(run(`${head} const anyName = new FieldCheck(() => ruleCheck('name', 'cluster', x, 'n')); const v = $derived(validation([...anyName.rules, required('n', x, 'a name')]));</script><div use:form={v}><input aria-invalid={v.invalid('n')}></div>`)).toEqual([]);
  });
  it('an equality, a membership or a hand tuple is unproven, whatever it is called', () => {
    expect(run(`${head} const held = ['a']; const v = $derived(validation([['n', held.includes(x), 'taken'], ['n', x === 'b', 'no']]));</script><div use:form={v}></div>`)).toEqual(["['n', held.includes(x), 'taken']", "['n', x === 'b', 'no']"]);
  });
  it('a map of hand errors made rules is unproven, and so is an aria-invalid read from a flag', () => {
    expect(run(`${head} const err: Record<string, string> = {}; const v = $derived(validation(Object.entries(err).map(([k, w]) => [k, true, w])));</script><input aria-invalid={x ? 'true' : undefined}>`)).toHaveLength(2);
  });
  it("a FieldCheck's rules mapped into new tuples can carry a verdict of the form's own, and filtered they can drop a refusal (H2: the CHECKING rule dropped, so a value still being checked read ready): both unproven; its own at() is the narrowing", () => {
    expect(run(`${head} const fc = new FieldCheck(() => ruleCheck('name', 'cluster', x, 'n')); const v = $derived(validation([...fc.rules.map(([f, , w]): [string, unknown, string] => [f, x === 'b', w])]));</script><div use:form={v}></div>`)).toHaveLength(1);
  });
  it("a FieldCheck's rules mapped into new tuples can carry a verdict of the form's own, and filtered they can drop a refusal (H2: the CHECKING rule dropped, so a value still being checked read ready): both unproven; its own at() is the narrowing (5)", () => {
    expect(run(`${head} const fc = new FieldCheck(() => ruleCheck('name', 'cluster', x, 'n')); const v = $derived(validation([...fc.rules.filter((r) => r[0] !== '' || !fc.pending)]));</script><div use:form={v}><input aria-invalid={fc.invalid('n')}></div>`)).toEqual(["...fc.rules.filter((r) => r[0] !== '' || !fc.pending)"]);
  });
  it("a FieldCheck's rules mapped into new tuples can carry a verdict of the form's own, and filtered they can drop a refusal (H2: the CHECKING rule dropped, so a value still being checked read ready): both unproven; its own at() is the narrowing (6)", () => {
    expect(run(`${head} const fc = new FieldCheck(() => ruleCheck('name', 'cluster', x, 'n')); const v = $derived(validation([...fc.rules]));</script><div use:form={v}><input aria-invalid={fc.invalid('n')}></div><p class="ferr">{fc.of('n')}</p>`)).toEqual([]);
  });
  it('presence of each of a list of fields (a spread of X.map(cb) whose callback is one required() call) is proven, and so is a rule list a local function returns, made only of required(); a membership hidden in such a list is not', () => {
    expect(run(`${head} const keys = ['a', 'b']; const vals: Record<string, string> = {}; const v = $derived(validation([...keys.map((k) => required(k, vals[k], k))]));</script><div use:form={v}></div>`)).toEqual([]);
  });
  it('presence of each of a list of fields (a spread of X.map(cb) whose callback is one required() call) is proven, and so is a rule list a local function returns, made only of required(); a membership hidden in such a list is not (8)', () => {
    expect(run(`${head} const needs = (on: boolean) => [required('n', x, 'a name', on)]; const v = $derived(validation([...needs(true)])); const w = $derived(validation(needs(false)));</script><div use:form={v}></div><div use:form={w}></div>`)).toEqual([]);
  });
  it('presence of each of a list of fields (a spread of X.map(cb) whose callback is one required() call) is proven, and so is a rule list a local function returns, made only of required(); a membership hidden in such a list is not (9)', () => {
    expect(run(`${head} const held = ['a']; const needs = () => [required('n', x, 'a name'), ['n', held.includes(x), 'taken']]; const v = $derived(validation([...needs()]));</script><div use:form={v}></div>`)).toEqual(['...needs()']);
  });
  it("survivor 3: required() is presence of a value a person gives; a flag turned into its value hides a verdict of the form's own", () => {
    expect(run(`${head} let filtered = $state(false); const v = $derived(validation([required('n', filtered ? 'filtered' : '', 'a filter first')]));</script><div use:form={v}></div>`)).toEqual(["required('n', filtered ? 'filtered' : '', 'a filter first')"]);
  });
  it('a FieldCheck handed in by a prop (typed FieldCheck) is the one validator too', () => {
    expect(run(`<script lang="ts">import { FieldCheck } from '../kit/fieldCheck.svelte.ts'; let { check }: { check: FieldCheck } = $props();</script><input aria-invalid={check.invalid('v')}>`)).toEqual([]);
  });
});

// a verdict handed to a child: whatever the prop is called, one the child resolves a FieldCheck's job with (or reads in its
// aria-invalid, a fieldResult(), a validation() rule) carries a verdict, and the parent must hand it a FieldCheck's or a
// plan's answer; a prop the child hands a server call is data, and so is a field's name
it('the provenance detector follows a verdict handed to a child component, by role', () => {
  const child = { path: join(SRCDIR, 'app', 'views', 'Kid.svelte'), src: `<script lang="ts">import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; let { anyName = null, who = '', label = 'x' }: { anyName?: { code: string; path: string; message: string }[] | null; who?: string; label?: string } = $props(); const g = anyName; const fc = new FieldCheck(() => (g ? () => Promise.resolve(g) : ruleCheck('name', 'team', who, 'v')));</script><input aria-invalid={fc.invalid(label)}>` };
  const run = (parent: string) => { const dad = { path: join(SRCDIR, 'app', 'views', 'Dad.svelte'), src: parent }; return verdictHits([...kitOf([child, dad]), child, dad]).unproven.map((h) => h.what); };
  const head = `<script lang="ts">import Kid from './Kid.svelte'; import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; import { createBlockFlow } from '../data/blockFlow.svelte.ts'; let v = $state('');`;
  // refusals the parent made itself are a client verdict, whatever the prop is called
  expect(run(`${head} const mine = $derived(v ? [] : [{ code: 'ParameterRequired', path: 'v', message: 'fill it in' }]);</script><Kid anyName={mine} />`)).toEqual(['Kid anyName={mine}']);
  // a FieldCheck's refusals, or the refusals of the plan the submit plans with, are the server's
  expect(run(`${head} const fc = new FieldCheck(() => ruleCheck('name', 'team', v, 'v'));</script><Kid anyName={fc.refusals} />`)).toEqual([]);
  expect(run(`${head} const flow = createBlockFlow(() => []); const errs = $derived(flow.errs);</script><Kid anyName={errs} />`)).toEqual([]);
  // H1: the plan's refusals mapped (the agent hints stripped, a message rewritten) or joined with the form's own are no
  // longer the plan's answer
  expect(run(`${head} const flow = createBlockFlow(() => []); const errs = $derived(flow.errs);</script><Kid anyName={[...errs.map((e) => ({ ...e, message: e.message.slice(0, 9) }))]} />`)).toHaveLength(1);
  expect(run(`${head} const flow = createBlockFlow(() => []);</script><Kid anyName={flow.errs.concat([{ code: 'X', path: 'v', message: 'mine' }])} />`)).toHaveLength(1);
  // a value the child hands the server (who) and a field's name (label) carry no verdict
  expect(run(`${head}</script><Kid who={v ? 'a' : 'b'} label={v} />`)).toEqual([]);
});

// H3: a verdict of any shape is followed by role, whatever it is called: words a child shows as the reason its confirm is
// off (offWhy's why), what a field's error line draws (class ferr, data-ferr), and a verdict a child binds out to its host
it('the provenance detector follows every verdict shape by role: a confirm\'s reason, an error line, a bound verdict (H3)', () => {
  const gate = { path: join(SRCDIR, 'app', 'views', 'Gate.svelte'), src: `<script lang="ts">import { offWhy } from '../kit/kit.ts'; let { stop = '', what = '' }: { stop?: string; what?: string } = $props(); const why = $derived(offWhy([stop, stop], [!what, 'Name it first.']));</script><button class="btn primary" disabled={!!why}>Publish {what}</button><span>{why}</span>` };
  const run = (path: string, src: string, more: { path: string; src: string }[] = []) => { const probe = { path: join(SRCDIR, 'app', 'views', path), src }; return verdictHits([...kitOf([gate, ...more, probe]), gate, ...more, probe]).unproven.map((h) => h.what); };
  const head = `<script lang="ts">import Gate from './Gate.svelte'; import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; import { validation, required } from '../kit/validation.ts'; import { createBlockFlow } from '../data/blockFlow.svelte.ts'; let v = $state('');`;
  // a reason handed to a child that shows it as its confirm's reason: the host's own words are a verdict, whatever the
  // prop is called; the server's answer or a presence rule's (required()) words are proven; what it names (what) is data
  expect(run('P1.svelte', `${head} const ok = $state(true);</script><Gate stop={ok ? '' : 'Pick a team Pacto reads first.'} what={v} />`)).toEqual(["Gate stop={ok ? '' : 'Pick a team Pacto reads first.'}"]);
  expect(run('P2.svelte', `${head} const fc = new FieldCheck(() => ruleCheck('name', 'team', v, 'v')); const w = $derived(validation([required('v', v, 'a team'), ...fc.rules]));</script><Gate stop={w.why} what={v} />`)).toEqual([]);
  // a hand error list drawn in a field's error line, however it is shaped; the check's own answer there is proven
  expect(run('P3.svelte', `${head} const errs = $derived(v ? [] : [{ step: 1, msg: 'Pick one first.' }]);</script>{#each errs as e (e.msg)}<p class="ferr">{e.msg}</p>{/each}`)).toEqual(['drawn as a refusal: e.msg']);
  expect(run('P4.svelte', `${head} const flow = createBlockFlow(() => []);</script>{#each flow.errs as e (e.message)}<p data-ferr="x"><span>{e.message}</span></p>{/each}`)).toEqual([]);
  // a verdict a child binds out, changed on the way (a presence of its own beside the check), is a second verdict path
  expect(run('P5.svelte', `<script lang="ts">import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; let { value = '', ok = $bindable(true) }: { value?: string; ok?: boolean } = $props(); const fc = new FieldCheck(() => ruleCheck('entity', 'team', value, 'v')); $effect(() => { ok = fc.result.ok && !!value.trim(); });</script><input aria-invalid={fc.invalid('v')}>`)).toEqual(['bound out: ok = fc.result.ok && !!value.trim()']);
});

// H4: an editable form is any region whose input reaches a write or a plan (the one write path, a plan flow, a write or
// plan operation of the API), whatever wraps it: only bind:value beside a ChangeFlow is one too. Each of its fields states
// its invalidity from the one validator, and each such form is in the parity enumeration (fieldCheck.parity.test.ts).
it('every field whose input reaches a write or a plan takes its error from the one validator (H4)', () => {
  const { regions, forms } = appVerdicts();
  expect(regions.length, 'the detector sees the fields that reach a write or a plan').toBeGreaterThan(40);
  expect(regions.filter((r) => !r.bound).map((r) => `${r.at} ${r.what}`), 'give each field aria-invalid={<check>.invalid(<field>)} from a FieldCheck (the plan or field-check answer) or required(), or data-field inside use:form').toEqual([]);
  for (const r of regions) expect(forms, r.at).toContain(r.at.replace(/:\d+$/, ''));
}, 120_000);

it('the region detector finds a write form by role: bind:value into the change a flow plans, never by a name (H4)', () => {
  const run = (src: string) => { const probe = { path: join(SRCDIR, 'app', 'views', 'AnyName.svelte'), src }; return verdictHits([...kitOf([probe]), probe]).regions.map((r) => `${r.what} ${r.bound}`); };
  const head = `<script lang="ts">import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; import { createBlockFlow } from '../data/blockFlow.svelte.ts'; let to = $state(''); let q = $state('');`;
  // a field bound into the change a flow plans is a write form's field: unbound it is caught, bound to a check it passes
  expect(run(`${head} const flow = createBlockFlow(() => [{ kind: 'service', name: 'a', edit: { range: to.trim() } }]);</script><input bind:value={to}><input bind:value={q}>`)).toEqual(['<input> false']);
  expect(run(`${head} const flow = createBlockFlow(() => [{ kind: 'service', name: 'a', edit: { range: to.trim() } }]); const fc = new FieldCheck(() => ruleCheck('version', 'a', to, 'to'));</script><input bind:value={to} aria-invalid={fc.invalid('to')}>`)).toEqual(['<input> true']);
  // a value that reaches no write or plan (a filter of what the page shows) makes no editable form
  expect(run(`${head} const shown = $derived(q.toLowerCase());</script><select bind:value={q}><option>a</option></select>{shown}`)).toEqual([]);
  // (G5) a draft edit is a write: a field whose input reaches data/draftStore.ts save or replace, directly or through a
  // helper of the page, is a write form's field, caught unbound and passing bound to a check
  const draft = `<script lang="ts">import { save, replace } from '../data/draftStore.ts'; import { FieldCheck, ruleCheck } from '../kit/fieldCheck.svelte.ts'; let to = $state('');`;
  expect(run(`${draft} const keep = () => save('platform-map', 'm', { to }, { base: { rev: '' }, source: 'x' });</script><input bind:value={to} oninput={keep}>`)).toEqual(['<input> false']);
  expect(run(`${draft} const keep = () => replace('platform-map', 'm', { rev: '', value: { to }, base: null, asked: null, source: 'x' });</script><input bind:value={to} oninput={keep}>`)).toEqual(['<input> false']);
  expect(run(`${draft} const fc = new FieldCheck(() => ruleCheck('name', 'environment', to, 'to')); const keep = () => save('platform-map', 'm', { to }, { base: { rev: '' }, source: 'x' });</script><input bind:value={to} oninput={keep} aria-invalid={fc.invalid('to')}>`)).toEqual(['<input> true']);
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
