// Test-only helpers compiled in runes mode (the `.svelte.ts` suffix), so a plain
// `*.test.ts` spec can obtain a reactive props object and toggle a mounted
// component's props (e.g. EntitySearch's `open`) to drive open/close transitions.
// Not shipped: imported only by test specs.
import { flushSync } from 'svelte';

/** reactiveProps wraps an initial props object in `$state` so mutating a property
 *  after mount() propagates into the mounted component. */
export function reactiveProps<T extends object>(initial: T): T {
  const s = $state(initial);
  return s;
}

/** sessionApi serves a test's session fixture through the two reads the session
 *  store makes: /api/session (the fixture without its delivery caller, naming
 *  the caller's user and groups as the API server does) and
 *  /api/delivery/caller (the fixture's caller, or a 404 where it has none),
 *  with owner teams narrowing who may answer unless the fixture says not. */
export function sessionApi(
  read: () => Promise<Record<string, unknown> | null | undefined>,
  NotFound: new (status: number, message: string) => Error,
) {
  return {
    session: async () => {
      const { caller, requireOwnerTeam: _r, teamNarrowing: _n, ...s } = (await read()) ?? {};
      const c = (caller ?? {}) as { user?: string; groups?: string[] };
      return { user: c.user, groups: c.groups, ...s };
    },
    deliveryCaller: async () => {
      const s = await read();
      if (!s?.caller) throw new NotFound(404, 'delivery is not served');
      return { requireOwnerTeam: !!s.requireOwnerTeam, teamNarrowing: s.teamNarrowing !== false, ...(s.caller as object) };
    },
  };
}

type OpenAPISchema = {
  $ref?: string; type?: string | string[]; enum?: unknown[]; format?: string;
  properties?: Record<string, OpenAPISchema>; items?: OpenAPISchema;
  additionalProperties?: OpenAPISchema | boolean;
};

let openAPISchemas: Record<string, OpenAPISchema> | undefined;

/** fullDetailFixture builds a value of a generated API schema (a component name of
 *  openapi.json, e.g. 'ProductServiceDetail') in which every property is present:
 *  enums take their first value, lists and maps hold one item and a schema that
 *  refers back to itself stops at an empty object. The field-homes DOM test renders
 *  pages with it, so a page that drops a field cannot pass for lack of data. */
export async function fullDetailFixture(name: string): Promise<Record<string, unknown>> {
  if (!openAPISchemas) {
    const { readFileSync } = await import('node:fs');
    const spec = JSON.parse(readFileSync(`${process.cwd()}/src/lib/generated/openapi.json`, 'utf8'));
    openAPISchemas = spec.components.schemas as Record<string, OpenAPISchema>;
  }
  const schemas = openAPISchemas;
  const build = (s: OpenAPISchema, prop: string, seen: string[]): unknown => {
    if (s.$ref) {
      const ref = s.$ref.slice(s.$ref.lastIndexOf('/') + 1);
      return seen.includes(ref) ? {} : build(schemas[ref], prop, [...seen, ref]);
    }
    if (s.enum?.length) return s.enum[0];
    const type = [s.type ?? 'object'].flat().find((t) => t !== 'null');
    if (type === 'array') return [build(s.items ?? {}, prop, seen)];
    if (type === 'string') return s.format === 'date-time' ? '2026-11-25T10:00:00Z' : `${prop}-value`;
    if (type === 'integer' || type === 'number') return 1;
    if (type === 'boolean') return true;
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(s.properties ?? {})) out[k] = build(v, k, seen);
    if (typeof s.additionalProperties === 'object') out.key = build(s.additionalProperties, 'key', seen);
    return out;
  };
  return build({ $ref: `#/components/schemas/${name}` }, name, []) as Record<string, unknown>;
}

/** listbox drives the themed Listbox primitive in a test the way a reader does: by
 *  its accessible name (or the first one under root), opening it to read or pick. */
export function listbox(root: ParentNode, name?: string) {
  const find = () => {
    const all = [...root.querySelectorAll<HTMLButtonElement>('[aria-haspopup="listbox"]')];
    const t = name === undefined ? all[0] : all.find((b) => b.getAttribute('aria-label') === name);
    if (!t) throw new Error(`no listbox ${name ?? ''} among ${all.map((b) => b.getAttribute('aria-label')).join(', ')}`);
    return t;
  };
  const box = () => find().closest('[data-listbox]') as HTMLElement;
  const open = () => {
    if (find().getAttribute('aria-expanded') !== 'true') find().click();
    flushSync();
    return box();
  };
  const close = () => {
    if (find().getAttribute('aria-expanded') === 'true') find().click();
    flushSync();
  };
  return {
    get trigger() { return find(); },
    /** The current value, '' for none. */
    get value() { return box().dataset.value ?? ''; },
    /** The text the closed control shows. */
    get text() { return (find().textContent ?? '').replace('▾', '').trim(); },
    options(): { value: string; label: string; disabled: boolean }[] {
      const out = [...open().querySelectorAll<HTMLElement>('[role="option"]')].map((o) => ({
        value: o.dataset.value ?? '', label: ((o.querySelector('bdi') ?? o).textContent ?? '').trim(), disabled: o.hasAttribute('aria-disabled'),
      }));
      close();
      return out;
    },
    labels(): string[] { return this.options().map((o) => o.label); },
    pick(value: string) {
      close(); // a fresh open clears a search typed before
      const o = open().querySelector<HTMLElement>(`[role="option"][data-value="${CSS.escape(value)}"]`);
      if (!o) throw new Error(`no option ${value}`);
      o.click();
      flushSync();
    },
    /** Types into the search field of a searchable listbox (it stays open). */
    search(text: string) {
      const f = open().querySelector<HTMLInputElement>('input[type="search"]');
      if (!f) throw new Error('not searchable');
      f.value = text;
      f.dispatchEvent(new Event('input', { bubbles: true }));
      flushSync();
      return [...box().querySelectorAll<HTMLElement>('[role="option"][data-value]')].filter((o) => o.dataset.row !== 'everything').map((o) => ((o.querySelector('bdi') ?? o).textContent ?? '').trim());
    },
    /** Searches, then picks the first match, as a reader of a long list does. */
    choose(text: string) {
      close();
      this.search(text);
      box().querySelector<HTMLElement>('[role="option"][data-row="option"]')?.click();
      flushSync();
    },
    get searchable() { const s = !!open().querySelector('input[type="search"]'); close(); return s; },
  };
}

/** asSelect reads a Listbox (the element or one inside it) through the shape a
 *  native select's test read: options as value and text, and value, whose setter picks. */
export function asSelect(el: Element | null | undefined) {
  if (!el) throw new Error('no listbox');
  const lb = listbox((el.closest('[data-listbox]') ?? el.querySelector('[data-listbox]') ?? el) as HTMLElement);
  return {
    get options() { return lb.options().map((o) => ({ value: o.value, textContent: o.label, disabled: o.disabled })); },
    get value() { return lb.value; },
    set value(v: string) { lb.pick(v); },
  };
}
