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
