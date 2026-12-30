// #706 W3 P2: panels ask only for required fields. Over generated schemas (any mix of required, optional, nested,
// free-form and block-naming fields, with and without values of their own), the builder's form (more) shows only the
// required leaves and the leaves holding a value of their own; every other leaf sits under the one More settings fold,
// and what the panel adds (extra) sits there with them.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import SchemaForm, { leaves, type JsonSchema } from './SchemaForm.svelte';

let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.forEach((a) => unmount(a)); apps = []; document.body.innerHTML = ''; });
const show = (props: Record<string, unknown>) => { const target = document.body.appendChild(document.createElement('div')); apps.push(mount(SchemaForm, { target, props: props as never })); flushSync(); return target; };

function gen(seed: number): { schema: JsonSchema; vals: Record<string, string>; slots: { path: string; kind: 'need'; offering: string }[] } {
  let x = seed; const rnd = () => ((x = (x * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
  const props: Record<string, JsonSchema> = {}, required: string[] = [], vals: Record<string, string> = {}, slots: { path: string; kind: 'need'; offering: string }[] = [];
  const n = 1 + Math.floor(rnd() * 9);
  for (let i = 0; i < n; i++) {
    const k = `f${i}${'x'.repeat(Math.floor(rnd() * 3))}`, r = rnd();
    props[k] = r < 0.15 ? { type: 'object', additionalProperties: true } : r < 0.3 ? { type: 'boolean' } : r < 0.45 ? { type: 'string', enum: ['a', 'b'] } : r < 0.6 ? { type: 'integer', minimum: 1 } : { type: 'string', description: 'A value. More words.' };
    if (rnd() < 0.35) required.push(k);
    if (rnd() < 0.25 && props[k].type !== 'object') vals[k] = props[k].type === 'boolean' ? 'true' : props[k].enum ? 'b' : '7';
    if (rnd() < 0.1 && props[k].type === 'string' && !props[k].enum) slots.push({ path: k, kind: 'need', offering: 'bucket' });
  }
  return { schema: { type: 'object', properties: props, required }, vals, slots };
}

describe('SchemaForm more: only required fields and fields with a value of their own show', () => {
  it.each(Array.from({ length: 60 }, (_, i) => i + 1))('seed %i', (seed) => {
    const { schema, vals, slots } = gen(seed);
    const extra = createRawSnippet(() => ({ render: () => '<p data-extra>ports</p>' }));
    const el = show({ schema, vals: { ...vals }, check: null, slots, more: true, extra });
    const fold = el.querySelector('[data-sf-more]');
    const outside = [...el.querySelectorAll<HTMLElement>('[name^="p."], [data-sf-list]')].filter((f) => !f.closest('[data-sf-more]')).map((f) => (f.getAttribute('name') ?? '').replace(/^p\./, '') || f.dataset.sfList);
    const want = leaves(schema).filter((l) => l.required || (vals[l.k] ?? '') !== '').map((l) => l.k);
    expect(outside.sort()).toEqual(want.sort());
    expect(el.querySelectorAll('[data-sf-more]').length, 'one fold').toBe(1);
    expect(el.querySelector('[data-sf-adv]'), 'no second fold').toBeNull();
    expect(fold?.querySelector('[data-extra]'), 'the panel\'s own inputs sit in the fold').not.toBeNull();
  });
});
