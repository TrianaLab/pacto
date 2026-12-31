// D2 (#706 4.2, W3 P3): an offering narrows its interface with an overlay that may only refuse more: a default, a limit
// (minimum and maximum for a number, the allowed values or a longest length for text) and whether teams see the field,
// once (producers.yaml overlay) and per environment (adapters.<env>.overlay). This is the one shape every editor of it
// writes (Offer to teams' Choices, Edit defaults on the offering) and reads back from the served implementation; whether
// it narrows is the plan's (block.CheckOfferingOverlays: OverlayWidens, ParameterHidden), never judged here.
// (its own words, never the schema keywords: the plan judges the schema, this only carries what a person set)
export type Narrow = { default?: unknown; min?: number; max?: number; longest?: number; values?: unknown[]; hidden?: boolean };
export type Narrows = Record<string, Narrow>;
export type OverlaySet = { all: Narrows; env: Record<string, Narrows> };
export const HIDDEN = 'x-pacto-hidden';
type Doc = { properties?: Record<string, Doc> } & Record<string, unknown>;

// the JSON Schema fragment of one set of narrowings, nested by the field's dotted key; null when it narrows nothing
export function overlayDoc(m: Narrows): Doc | null {
  const root: Doc = {};
  const set = (v: unknown) => v !== undefined && v !== '' && !(typeof v === 'number' && Number.isNaN(v));
  for (const [k, n] of Object.entries(m)) {
    const node: Record<string, unknown> = { ...(set(n.default) ? { default: n.default } : {}), ...(set(n.min) ? { minimum: n.min } : {}), ...(set(n.max) ? { maximum: n.max } : {}), ...(set(n.longest) ? { maxLength: n.longest } : {}), ...(n.values?.length ? { enum: n.values } : {}), ...(n.hidden ? { [HIDDEN]: true } : {}) };
    if (!Object.keys(node).length) continue;
    let at = root;
    const path = k.split('.');
    for (const p of path.slice(0, -1)) at = ((at.properties ??= {})[p] ??= {});
    (at.properties ??= {})[path.at(-1)!] = { ...(at.properties?.[path.at(-1)!] ?? {}), ...node };
  }
  return root.properties ? root : null;
}

// the narrowings a served overlay holds, by dotted key (the shape overlayDoc writes)
export function narrowsOf(doc: unknown, at = ''): Narrows {
  const props = (doc as Doc | null)?.properties ?? {};
  return Object.fromEntries(Object.entries(props).flatMap(([k, node]): [string, Narrow][] => {
    if (node.properties) return Object.entries(narrowsOf(node, `${at}${k}.`));
    const { default: def, minimum: min, maximum: max, maxLength: longest, enum: values, [HIDDEN]: hidden } = node as Record<string, unknown>;
    const n = Object.fromEntries(Object.entries({ default: def, min, max, longest, values, hidden: hidden === true ? true : undefined }).filter(([, v]) => v !== undefined)) as Narrow;
    return [[`${at}${k}`, n]];
  }));
}

// the overlay set the served implementation holds (Fleet.OfferingImplementation overlay, envOverlays)
export const overlayOf = (impl: { overlay?: unknown; envOverlays?: Record<string, unknown> } | null | undefined): OverlaySet => ({
  all: narrowsOf(impl?.overlay), env: Object.fromEntries(Object.entries(impl?.envOverlays ?? {}).map(([e, d]) => [e, narrowsOf(d)])),
});

// the offering edit paths that set it (pacto block plan offering/<name> --set overlay=… --set adapters.<env>.overlay=…);
// was: the set published now, so a narrowing cleared there is dropped (null), and a new offering sets only what it narrows
export function overlayEdit(o: OverlaySet, was?: OverlaySet): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  const put = (path: string, now: Narrows, before: Narrows | undefined) => { const d = overlayDoc(now); if (d) out[path] = d; else if (before && overlayDoc(before)) out[path] = null; };
  put('overlay', o.all, was?.all);
  for (const e of new Set([...Object.keys(o.env), ...Object.keys(was?.env ?? {})])) put(`adapters.${e}.overlay`, o.env[e] ?? {}, was?.env[e]);
  return out;
}

// the field and environment ('' every one) a plan refusal names in an overlay, null for any other path
export function overlayAt(path = ''): { env: string; field: string } | null {
  const m = /(?:^|\.)(?:adapters\.([^.]+)\.)?overlay\.properties\.(.+)$/.exec(path);
  return m ? { env: m[1] ?? '', field: m[2].replace(/\.properties\./g, '.').replace(/\.(default|minimum|maximum|maxLength|enum|x-pacto-hidden)$/, '') } : null;
}

// a typed value from what a person typed, by the field's type: a number for a number, true or false, else the text
export function typedAs(type: string, v: string): unknown {
  const t = v.trim();
  if (t === '') return undefined;
  if (type === 'integer' || type === 'number') { const n = Number(t); return Number.isNaN(n) ? t : n; }
  if (type === 'boolean') return t === 'true';
  return t;
}
