// Test-only helpers compiled in runes mode (the `.svelte.ts` suffix), so a plain
// `*.test.ts` spec can obtain a reactive props object and toggle a mounted
// component's props (e.g. EntitySearch's `open`) to drive open/close transitions.
// Not shipped: imported only by test specs.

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
