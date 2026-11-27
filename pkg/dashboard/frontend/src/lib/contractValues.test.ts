import { describe, it, expect } from 'vitest';
import { configKeys, keysView, cellOf, matrixColumns, columnsPerPage, matrixView, envFilter, readinessView, checkStatus, SENSITIVE, type Configuration, type Environment } from './contractValues.ts';

const block = (name: string, n: number): Configuration => ({
  name,
  content: { properties: Array.from({ length: n }, (_, i) => ({ key: `k${i}`, type: 'string', value: i % 10 === 0 ? SENSITIVE : i % 2 ? '30' : '(any)', required: i % 3 === 0, description: `key ${i}` })) },
  values: { items: [{ key: 'k1', value: 'inline' }, { key: 'k0', value: 'hunter2' }, { key: 'dbPassword', value: 's3cret' }, { key: 'extra', value: 'x' }] },
});

describe('configuration keys', () => {
  it('config150KeysPage: 150 keys page at fifty, searchable and filtered', () => {
    const rows = configKeys([block('api', 100), block('worker', 50)]).filter((r) => /^k/.test(r.key));
    expect(rows).toHaveLength(150);
    const first = keysView(rows, '', '', 0);
    expect(first.items).toHaveLength(50);
    expect(first.page).toEqual({ total: 150, offset: 0, limit: 50 });
    expect(keysView(rows, '', '', 100).items).toHaveLength(50);
    expect(keysView(rows, 'worker', '', 0).counts.all).toBe(50);
    const req = keysView(rows, '', 'required', 0);
    expect(req.counts.required).toBe(rows.filter((r) => r.required).length);
    expect(req.items.every((r) => r.required)).toBe(true);
    expect(keysView(rows, '', 'secret', 0).items.every((r) => r.secret)).toBe(true);
  });

  it('secretNeverRendered: a secret keeps its name and loses its default and value', () => {
    const rows = configKeys([block('api', 12)]);
    const k0 = rows.find((r) => r.key === 'k0')!;
    expect(k0).toMatchObject({ secret: true, def: '', value: '' });
    const pw = rows.find((r) => r.key === 'dbPassword')!;
    expect(pw).toMatchObject({ secret: true, value: '' });
    expect(JSON.stringify(rows)).not.toMatch(/hunter2|s3cret|\(sensitive\)/);
    expect(rows.find((r) => r.key === 'k1')).toMatchObject({ def: '30', value: 'inline', secret: false });
    expect(rows.find((r) => r.key === 'extra')).toMatchObject({ value: 'x', type: '' });
  });

  it('a block whose schema is unread still lists its declared values', () => {
    expect(configKeys([{ name: 'x', content: { unavailable: 'gone' } }])).toEqual([]);
    expect(configKeys([{ name: 'x', values: { items: [{ key: 'a', value: '1' }] } }])).toHaveLength(1);
  });
});

describe('values per environment', () => {
  const rows = configKeys([{ name: 'api', content: { properties: [{ key: 'port', value: '80' }, { key: 'host', value: '(any)' }, { key: 'pw', value: SENSITIVE }] } }]);
  const [port, host, pw] = rows;
  it('marks each cell set by file, default, not set, secret or unknown', () => {
    const prod: Environment = { name: 'prod', file: 'v/prod.yaml', sets: [{ configuration: 'api', path: 'port' }, { configuration: 'api', path: 'pw' }] };
    expect(cellOf(prod, port).state).toBe('file');
    expect(cellOf(prod, host).state).toBe('unset');
    expect(cellOf(prod, pw)).toEqual({ state: 'secret', title: 'Secret: its value is never read or shown; set by v/prod.yaml' });
    expect(cellOf({ name: 'dev' }, port)).toEqual({ state: 'default', title: 'Default 80: no values file' });
    expect(cellOf({ name: 'x', file: 'f', setsUnread: 'gone' }, port).state).toBe('unknown');
    expect(cellOf({ name: 'x', file: 'f', sets: [], setsTotal: 300 }, port).state).toBe('unknown');
    expect(cellOf({ name: 'x', file: 'f', sets: [] }, port).title).toBe('Default 80: f does not set it');
  });

  it('matrix120x100: past eight environments the temporary ones aggregate', () => {
    const envs: Environment[] = Array.from({ length: 120 }, (_, i) => ({ name: `e${i}`, lifetime: i < 20 ? 'persistent' : 'temporary', expired: i >= 116 }));
    const m = matrixColumns(envs);
    expect(m).toMatchObject({ temporary: 100, expired: 4 });
    expect(m.columns).toHaveLength(20);
    expect(matrixColumns(envs.slice(0, 8)).columns).toHaveLength(8);
    const keys = Array.from({ length: 100 }, (_, i) => ({ ...port, key: `k${i}` }));
    const v = matrixView(keys, m.columns, 50, 0, columnsPerPage(390));
    expect(v.rows).toHaveLength(50);
    expect(v.columns.length).toBeGreaterThan(0);
    expect(v.columns.length * 56 + 160).toBeLessThanOrEqual(390);
    expect(columnsPerPage(0)).toBe(1);
    expect(columnsPerPage(4000)).toBe(12);
    expect(envFilter(envs, 'expired')).toHaveLength(4);
    expect(envFilter(envs, 'persistent')).toHaveLength(20);
    expect(envFilter(envs, '')).toHaveLength(120);
  });
});

describe('readiness', () => {
  it('readiness120Claims: grouped by category, paged at fifty', () => {
    const checks = Array.from({ length: 120 }, (_, i) => ({ id: `c${i}`, category: ['security', 'operations', ''][i % 3], status: ['done', 'partial', 'not-done', 'deferred'][i % 4], weight: 2, earnedWeight: i % 4 === 0 ? 2 : 0 }));
    const v = readinessView(checks, '', 0);
    expect(v.shown).toBe(50);
    expect(v.page.total).toBe(120);
    expect(v.categories.map((c) => c.label)).toEqual(['All', 'security 10/40', 'operations 10/40', 'uncategorized 10/40']);
    const sec = readinessView(checks, 'security', 0);
    expect(sec.page.total).toBe(40);
    expect(sec.groups.map((g) => g.category)).toEqual(['security']);
    expect(readinessView(checks, 'uncategorized', 0).page.total).toBe(40);
  });

  it('says every status in a glyph and a word, an unknown one as unknown', () => {
    expect(checkStatus('done')).toMatchObject({ glyph: '✓', word: 'done' });
    expect(checkStatus('blocked')).toMatchObject({ glyph: '?', word: 'blocked' });
    expect(checkStatus(undefined).word).toBe('unknown');
  });
});
