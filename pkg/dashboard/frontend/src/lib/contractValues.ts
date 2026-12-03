/**
 * The contract page's configuration, values per environment and readiness (#600 P19),
 * as pure functions so the page and its tests read one answer. Every word comes from a
 * schema property, a declared value, an environment's values file or the readiness
 * assessment. A secret is never carried past this file: a sensitive key keeps its name
 * and loses its value, and a values file is read for which paths it sets, never what.
 */
import { clientPage, type PageWire } from './paging.ts';

interface Preview<T> { total?: number; count?: number; truncated?: boolean; items?: T[] | null }
interface Property { key: string; type?: string; value?: string; required?: boolean; description?: string }
export interface Configuration {
  name: string; required?: boolean; schema?: string; ref?: string;
  content?: { properties?: Property[] | null; total?: number; truncated?: boolean; unavailable?: string } | null;
  values?: Preview<{ key: string; value: string }>;
}
export interface Environment {
  name: string; file?: string; lifetime?: string; expired?: boolean;
  sets?: { configuration: string; path: string }[] | null; setsTotal?: number; setsUnread?: string;
}

/** SENSITIVE is the value the server writes for a writeOnly schema property. */
export const SENSITIVE = '(sensitive)';
// The key names schemax.SensitiveKey masks, for a declared value with no schema property.
const SENSITIVE_NAME = /password|passwd|secret|token|key|credential|private|dsn/i;

/** KeyRow is one configuration key as a card says it. A secret has no value here. */
export interface KeyRow {
  block: string; key: string; type: string; required: boolean;
  /** The schema default, '' when none or secret. */
  def: string;
  /** The value the contract declares inline, '' when none or secret. */
  value: string;
  description: string; secret: boolean;
}

/**
 * configKeys flattens every configuration block into its keys: each schema property,
 * then each declared value no property names. A writeOnly property, or a declared
 * value whose key name reads as sensitive, is a secret: its default and value are
 * dropped here, so no later step can render them.
 */
export function configKeys(configs: Configuration[]): KeyRow[] {
  const rows: KeyRow[] = [];
  for (const c of configs) {
    const props = c.content?.properties ?? [];
    const values = new Map((c.values?.items ?? []).map((v) => [v.key, v.value]));
    for (const p of props) {
      const secret = p.value === SENSITIVE || SENSITIVE_NAME.test(p.key);
      rows.push({
        block: c.name, key: p.key, type: p.type ?? '', required: !!p.required, description: p.description ?? '', secret,
        def: secret || !p.value || p.value === '(any)' ? '' : p.value,
        value: secret ? '' : values.get(p.key) ?? '',
      });
      values.delete(p.key);
    }
    for (const [key, value] of values) {
      const secret = SENSITIVE_NAME.test(key);
      rows.push({ block: c.name, key, type: '', required: false, description: '', secret, def: '', value: secret ? '' : value });
    }
  }
  return rows;
}

export const KEYS_PER_PAGE = 50;
export type KeyFilter = '' | 'required' | 'secret';

/** keysView is one page of the keys a search and a filter keep, with the filter counts. */
export function keysView(rows: KeyRow[], q: string, filter: string, offset: number): { items: KeyRow[]; page: PageWire; counts: { all: number; required: number; secret: number } } {
  const needle = q.trim().toLowerCase();
  const found = needle ? rows.filter((r) => `${r.block} ${r.key} ${r.description}`.toLowerCase().includes(needle)) : rows;
  const kept = found.filter((r) => (filter === 'required' ? r.required : filter === 'secret' ? r.secret : true));
  const counts = { all: found.length, required: found.filter((r) => r.required).length, secret: found.filter((r) => r.secret).length };
  return { ...clientPage(kept, offset, KEYS_PER_PAGE), counts };
}

/** CellState is what an environment does with one key. */
export type CellState = 'file' | 'default' | 'unset' | 'secret' | 'unknown';
export const CELL: Record<CellState, { glyph: string; word: string }> = {
  file: { glyph: 'F', word: 'file' },
  default: { glyph: '·', word: 'default' },
  unset: { glyph: '–', word: 'not set' },
  secret: { glyph: '🔒', word: 'secret' },
  unknown: { glyph: '?', word: 'unknown' },
};

/**
 * cellOf is what env does with key: a secret is only ever "secret"; a values file
 * that could not be read, or whose list of paths was cut short and leaves this one
 * out, is unknown; otherwise the file sets it or the schema default applies.
 */
export function cellOf(env: Environment, row: KeyRow): { state: CellState; title: string } {
  const set = (env.sets ?? []).some((s) => s.configuration === row.block && s.path === row.key);
  if (row.secret) return { state: 'secret', title: `Secret: its value is never read or shown${set ? `; set by ${env.file}` : ''}` };
  if (env.setsUnread) return { state: 'unknown', title: `Unknown: ${env.setsUnread}` };
  if (set) return { state: 'file', title: `Set by ${env.file}` };
  if (env.setsTotal) return { state: 'unknown', title: 'Unknown: the values file sets more paths than the dashboard holds' };
  const why = env.file ? `${env.file} does not set it` : 'no values file';
  return row.def ? { state: 'default', title: `Default ${row.def}: ${why}` } : { state: 'unset', title: `Not set: ${why} and the schema has no default` };
}

/** MATRIX_SPREAD is how many environments the matrix draws before temporary ones aggregate. */
export const MATRIX_SPREAD = 8;

/**
 * matrixColumns is the environments the matrix draws: every one up to eight, else the
 * persistent ones (and those that declare no lifetime) with the temporary ones counted
 * in one aggregate, opened as cards through the environment filter.
 */
export function matrixColumns(envs: Environment[]): { columns: Environment[]; temporary: number; expired: number } {
  if (envs.length <= MATRIX_SPREAD) return { columns: envs, temporary: 0, expired: 0 };
  const temp = envs.filter((e) => e.lifetime === 'temporary');
  return { columns: envs.filter((e) => e.lifetime !== 'temporary'), temporary: temp.length, expired: temp.filter((e) => e.expired).length };
}

export const MATRIX_ROWS = 50;
/** The narrowest an environment column gets, and the key column, in px. */
export const COL_MIN = 56;
export const KEY_COL = 160;

/** columnsPerPage is how many environment columns fit width without a horizontal scroll. */
export function columnsPerPage(width: number): number {
  return Math.max(1, Math.min(12, Math.floor((Math.max(0, width) - KEY_COL) / COL_MIN)));
}

/** matrixView is the page of rows and the page of columns the matrix draws. */
export function matrixView(rows: KeyRow[], columns: Environment[], rowOffset: number, colOffset: number, perPage: number) {
  const r = clientPage(rows, rowOffset, MATRIX_ROWS);
  const c = clientPage(columns, colOffset, perPage);
  return { rows: r.items, rowPage: r.page, columns: c.items, colPage: c.page };
}

/** envFilter keeps the environments of one lifetime, or the expired ones. */
export function envFilter(envs: Environment[], f: string): Environment[] {
  return envs.filter((e) => !f || (f === 'expired' ? e.expired : e.lifetime === f));
}

export interface Check { id: string; type?: string; category?: string; status?: string; evidence?: string; description?: string; weight: number; earnedWeight: number; excluded?: boolean }
export const CHECKS_PER_PAGE = 50;
export const CHECK_STATUS: Record<string, { glyph: string; word: string; tone: string }> = {
  done: { glyph: '✓', word: 'done', tone: 'ok' },
  partial: { glyph: '◐', word: 'partial', tone: 'warn' },
  'not-done': { glyph: '✕', word: 'not done', tone: 'err' },
  deferred: { glyph: '–', word: 'deferred', tone: 'neutral' },
};
/** checkStatus is a claim's status in a glyph and a word; one Pacto does not know is unknown. */
export const checkStatus = (s?: string) => CHECK_STATUS[s ?? ''] ?? { glyph: '?', word: s || 'unknown', tone: 'neutral' };

/**
 * readinessView is one page of the readiness claims of a category (all when none),
 * grouped by category on the page, and each category's done count over every claim.
 */
export function readinessView(checks: Check[], category: string, offset: number) {
  const by = new Map<string, { n: number; done: number }>();
  for (const c of checks) {
    const g = by.get(c.category || 'uncategorized') ?? { n: 0, done: 0 };
    g.n++;
    if (c.status === 'done') g.done++;
    by.set(c.category || 'uncategorized', g);
  }
  const categories = [{ value: '', label: 'All', count: checks.length }, ...[...by].map(([c, g]) => ({ value: c, label: `${c} ${g.done}/${g.n}`, count: undefined as number | undefined }))];
  const kept = category ? checks.filter((c) => (c.category || 'uncategorized') === category) : checks;
  const { items, page } = clientPage(kept, offset, CHECKS_PER_PAGE);
  const groups: { category: string; items: Check[] }[] = [];
  for (const c of items) {
    const name = c.category || 'uncategorized';
    const g = groups.find((x) => x.category === name) ?? groups[groups.push({ category: name, items: [] }) - 1];
    g.items.push(c);
  }
  return { categories, groups, page, shown: items.length };
}
