// The Settings page's reading of the settings kind's input schema: the
// groups and fields a form draws, the keys only a person changes, and the
// values document a change publishes. Every key comes from the schema; the
// page holds no list of its own.

/* eslint-disable @typescript-eslint/no-explicit-any */
export type Schema = Record<string, any>;
export type Values = Record<string, any>;

/** The tier a node of the settings document carries when only a person changes it. */
const SENSITIVE_PERSON = 'sensitive-person';

export type Control = 'bool' | 'enum' | 'number' | 'text' | 'list' | 'code';

export interface Field {
  key: string;
  label: string;
  help: string;
  control: Control;
  options: string[];
  min?: number;
  max?: number;
  def: unknown;
  sensitive: boolean;
  /** The schema marks it readOnly: another document holds it, so the page shows it and edits nothing. */
  readOnly: boolean;
  /** An enum that mixes booleans with strings (auto, true, false): its true and false options set booleans. */
  enumBool?: boolean;
}

export interface Group {
  key: string;
  title: string;
  help: string;
  fields: Field[];
}

const props = (node: Schema): Record<string, Schema> | null =>
  node && typeof node.properties === 'object' && node.properties ? node.properties : null;

/**
 * The dotted paths of the nodes tagged x-pacto-tier: sensitive-person, sorted
 * ("" is the document itself), as the server's block.SensitiveKeys reads them.
 */
export function sensitiveKeysFromSchema(schema: Schema): string[] {
  const out: string[] = [];
  const walk = (node: Schema, path: string) => {
    if (node?.['x-pacto-tier'] === SENSITIVE_PERSON) out.push(path);
    for (const [name, sub] of Object.entries(props(node) ?? {})) walk(sub, path ? `${path}.${name}` : name);
  };
  walk(schema, '');
  return out.sort();
}

/** Whether a change to key needs a person: a sensitive node is the key, above it or under it. */
export function needsPerson(sensitive: string[], key: string): boolean {
  return sensitive.some((s) => s === '' || s === key || key.startsWith(`${s}.`) || s.startsWith(`${key}.`));
}

function controlOf(node: Schema): Pick<Field, 'control' | 'options' | 'min' | 'max' | 'enumBool'> {
  const types = (Array.isArray(node.type) ? node.type : [node.type]).filter((t: unknown) => t && t !== 'null');
  const raw = (Array.isArray(node.enum) ? node.enum : []).filter((v: unknown) => v !== null);
  const enumOf = [...new Set(raw.map(String))];
  if (enumOf.length && types.every((t: string) => t === 'string')) return { control: 'enum', options: enumOf, enumBool: raw.some((v: unknown) => typeof v === 'boolean') || undefined };
  if (types.length === 1 && types[0] === 'boolean') return { control: 'bool', options: [] };
  if (types.length === 1 && (types[0] === 'integer' || types[0] === 'number')) return { control: 'number', options: [], min: node.minimum, max: node.maximum };
  if (types.length === 1 && types[0] === 'string') return { control: 'text', options: [] };
  if (types.length === 1 && types[0] === 'array' && node.items?.type === 'string' && !node.items.enum) return { control: 'list', options: [] };
  return { control: 'code', options: [] };
}

/** The form's groups: one per top-level key, its leaves as fields; top-level leaves under General. */
export function fieldsOf(schema: Schema): Group[] {
  const sensitive = sensitiveKeysFromSchema(schema);
  const field = (key: string, node: Schema): Field => ({
    key, label: keyWords(key), help: String(node.description ?? ''), def: node.default,
    sensitive: needsPerson(sensitive, key), readOnly: node.readOnly === true, ...controlOf(node),
  });
  const leaves = (node: Schema, path: string, out: Field[]) => {
    const p = props(node);
    if (!p || !Object.keys(p).length) { out.push(field(path, node)); return; }
    for (const [name, sub] of Object.entries(p)) leaves(sub, `${path}.${name}`, out);
  };
  const general: Field[] = [];
  const groups: Group[] = [];
  for (const [name, node] of Object.entries(props(schema) ?? {})) {
    if (!props(node) || !Object.keys(props(node)!).length) { general.push(field(name, node)); continue; }
    const fields: Field[] = [];
    leaves(node, name, fields);
    groups.push({ key: name, title: name, help: String(node.description ?? ''), fields });
  }
  if (general.length) groups.unshift({ key: '', title: 'General', help: 'The settings at the top of the document', fields: general });
  return groups;
}

/** The value at a dotted key, undefined when absent. */
function getPath(doc: Values, key: string): unknown {
  let at: unknown = doc;
  for (const k of key.split('.')) {
    if (!at || typeof at !== 'object') return undefined;
    at = (at as Values)[k];
  }
  return at;
}

/** The value a field shows: the declared one, else the schema's default. */
export function valueOf(current: Values, f: Field): unknown {
  const v = getPath(current, f.key);
  return v === undefined ? f.def : v;
}

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** The edits that change something, as [key, was, now]. */
export function changes(current: Values, fields: Field[], edits: Values): [string, unknown, unknown][] {
  const byKey = new Map(fields.map((f) => [f.key, f]));
  return Object.entries(edits).flatMap(([k, now]) => {
    const f = byKey.get(k);
    const was = f ? valueOf(current, f) : getPath(current, k);
    return same(was, now) ? [] : [[k, was, now] as [string, unknown, unknown]];
  });
}

/** The whole document a change publishes: the declared values with the edits set over them. */
export function mergeEdits(current: Values, edits: Values): Values {
  const out: Values = JSON.parse(JSON.stringify(current ?? {})); // a reactive proxy does not structuredClone
  for (const [key, v] of Object.entries(edits)) {
    const parts = key.split('.');
    let at = out;
    for (const k of parts.slice(0, -1)) {
      if (!at[k] || typeof at[k] !== 'object' || Array.isArray(at[k])) at[k] = {};
      at = at[k];
    }
    at[parts.at(-1)!] = v;
  }
  return out;
}

/** A value as a reader reads it. */
export function show(v: unknown): string {
  if (v === undefined || v === null || v === '') return 'not set';
  if (typeof v === 'boolean') return v ? 'on' : 'off';
  if (Array.isArray(v)) return v.length ? v.map((x) => (typeof x === 'object' ? JSON.stringify(x) : humanValue(String(x)))).join(', ') : 'none';
  if (typeof v === 'object') return JSON.stringify(v);
  return humanValue(String(v));
}

// R4-25 (RC22): a setting's value and name in words. A Go duration reads in the largest units that fit (168h is 7 days,
// 90m is 1 hour 30 minutes); a key's last segment reads as words, its acronyms kept (issuerURL is issuer URL).
const UNITS: [number, string][] = [[86400, 'day'], [3600, 'hour'], [60, 'minute'], [1, 'second']];
export function humanValue(v: string): string {
  const m = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(v.trim());
  if (!m || !v.trim() || (!m[1] && !m[2] && !m[3])) return v;
  let r = (+(m[1] ?? 0)) * 3600 + (+(m[2] ?? 0)) * 60 + (+(m[3] ?? 0));
  const out: string[] = [];
  for (const [n, u] of UNITS) { const q = Math.floor(r / n); if (q && out.length < 2) { out.push(`${q} ${u}${q === 1 ? '' : 's'}`); r -= q * n; } else if (out.length) break; }
  return out.join(' ') || '0 seconds';
}
export const keyWords = (key: string): string => {
  const w = (key.split('.').at(-1) ?? key).replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/[_-]+/g, ' ').split(' ').filter(Boolean).map((x) => (/^[A-Z0-9]+$/.test(x) && x.length > 1 ? x : x.toLowerCase())).join(' ');
  return w ? w[0].toUpperCase() + w.slice(1) : key;
};

/** The value a control's raw input sets. */
export function parseInput(f: Field, raw: string | boolean): unknown {
  if (f.control === 'bool') return raw === true;
  if (f.control === 'number') return raw === '' ? undefined : Number(raw);
  if (f.control === 'list') return String(raw).split(',').map((s) => s.trim()).filter(Boolean);
  if (f.enumBool && (raw === 'true' || raw === 'false')) return raw === 'true';
  return raw;
}
