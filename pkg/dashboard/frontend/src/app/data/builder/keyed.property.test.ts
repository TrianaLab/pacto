// R10-07 (RC46): one draft per object and source. For every registered draft kind, a second start from the same object and
// source is the same draft (one record, one count on every page); a new service's draft is keyed to the golden path it
// started from, so a second golden-path click offers the first back instead of making a twin, and no two drafts share a
// name; a draft keeps one createdAt across its edits; every page's pending figure counts only the drafts it lists.
import { describe, it, expect, beforeEach } from 'vitest';
import * as store from '../draftStore.ts';
import { localAt, pendingAt, EDIT_AT } from './drafts.ts';
import { draftFrom, sourceOf, templateName, newDrafts, saveCanvas, type Canvas } from '../../views/arrives/canvas.ts';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

beforeEach(() => localStorage.clear());
const gpCanvas = (id: string, name: string, gp: string): Canvas => ({ id, env: 'test', scope: name, by: 'alice', at: '2026-12-24T08:00:00Z', nodes: [{ id: 'n1', kind: 'service', name, start: { k: 'golden-path', ref: 'r', gp } }], edges: [] });

describe('R10-07: drafts keyed to object and source (RC46)', () => {
  it.each(Object.keys(store.DRAFT_KINDS))('%s: two starts from one object and source are one draft, counted once', (kind) => {
    for (let i = 0; i < 2; i++) store.save(kind, 'x', { name: 'x', scope: 'orders', by: 'alice', nodes: [{ kind: 'service', name: 'orders', pub: true }], v: i }, { base: { rev: 'r1' }, source: 'src' });
    expect(store.all().filter((r) => r.kind === kind)).toHaveLength(1);
    const w = EDIT_AT[kind] ? localAt({ build: true }, 'alice').concat(localAt({ kind: 'service', name: 'orders' }, 'alice'), localAt({ page: '#/settings' }, 'alice')) : [];
    expect(w.filter((x) => x.kind === kind).length).toBeLessThanOrEqual(1);
  });
  it('a golden path that started a draft is offered back: the door finds it by its source, a twin is never made', () => {
    saveCanvas(gpCanvas('cv1', 'payments-http-service', 'http-service'));
    expect(sourceOf({ k: 'golden-path', ref: 'r', gp: 'http-service' })).toBe('gp:http-service');
    expect(draftFrom('gp:http-service', 'alice')).toBe('payments-http-service');
    expect(draftFrom('gp:other', 'alice')).toBe('');
    // a start that goes ahead anyway (Discard it and start again kept another) never takes a name another draft holds
    const c: Canvas = { env: 'test', nodes: [], edges: [] };
    expect(templateName(c, 'http-service', 'payments', newDrafts('alice'))).toBe('payments-http-service-2');
  });
  it('a draft keeps one createdAt across its edits (Started by, Kept since and its row read one moment)', () => {
    store.save('wizard', 'offer', { name: 'a' }, { base: { rev: '' }, source: 's' });
    const first = store.read('wizard', 'offer')!;
    const since = store.startedAt(first);
    store.save('wizard', 'offer', { name: 'b' }, { base: { rev: '' }, source: 's' });
    expect(store.startedAt(store.read('wizard', 'offer')!)).toBe(since);
    saveCanvas(gpCanvas('cv1', 'p', 'g'));
    expect(localAt({ build: true }, 'alice').find((x) => x.kind === 'canvas')?.at).toBe(Date.parse('2026-12-24T08:00:00Z'));
  });
  it('a page counts only the drafts it lists; the rest are named elsewhere, never in its figure', () => {
    store.save('wizard', 'offer', { goal: 'offer', name: 's3-bucket' }, { base: { rev: '' }, source: 'run:s3' });
    const l = { drafts: [{ id: 'd1', kind: 'service', name: 'payments-webhooks', author: 'bob' }] } as never;
    const at = pendingAt(l, { kind: 'service', name: 'payments-webhooks' }, localAt({ kind: 'service', name: 'payments-webhooks' }, 'alice'), 'alice')!;
    expect(at.rows).toHaveLength(1);
    expect(at.elsewhere.map((x) => x.title).join()).toMatch(/s3-bucket/);
  });
  it('two drafts of one object from two sources are two rows; Discard of one removes exactly that record (R11 item 19)', async () => {
    const { removeDraft } = await import('../facts.ts');
    store.save('wizard', 'offer', { goal: 'offer', name: 'a' }, { base: { rev: '' }, source: 'run:a' });
    store.save('wizard', 'offer', { goal: 'offer', name: 'b' }, { base: { rev: '' }, source: 'run:b' });
    const rows = localAt({ build: true }, 'alice').filter((x) => x.kind === 'wizard');
    expect(new Set(rows.map((r) => r.key)).size, 'each row keyed by object, source and base').toBe(2);
    const older = rows.find((r) => store.recordOf(r.key)?.source === 'run:a')!;
    removeDraft(older.key);
    expect(store.all().filter((r) => r.kind === 'wizard').map((r) => r.source)).toEqual(['run:b']);
  });
  it('every list of drafts in this browser offers Discard through the one removal, and its heading draws no count', () => {
    const src = readFileSync(join(__dirname, '..', '..', 'kit', 'PendingDrafts.svelte'), 'utf8');
    expect(src).toMatch(/data-draft-discard=\{l\.key\}[^>]*onclick=\{\(\) => removeDraft\(/);
    // one figure, one place: drafts.pending is Build's figure; a list of them elsewhere names its rows, never their count
    expect(src).not.toMatch(/figAttrs\('drafts\.pending'/);
    expect(src, 'the heading counts this page only, never "N of all"').not.toMatch(/at\.all > at\.total/);
  });
  it('every waiting proposal Build\'s catalog lists offers Withdraw as Pending drafts does, to who may withdraw it (R11-07)', () => {
    const src = readFileSync(join(__dirname, '..', '..', 'views', 'arrives', 'BuildCatalog.svelte'), 'utf8');
    for (const row of ['data-bk-waiting={w.n}', 'data-bk-waiting-gp={w.n}']) {
      const li = src.slice(src.indexOf(row), src.indexOf('</li>', src.indexOf(row)));
      expect(li, row).toMatch(/\{#if w\.d && mayWithdraw\(w\.d\)\}[^]*<Act action=\{withdrawOf\(w\.d\)\}[^>]*>Withdraw<\/Act>/);
    }
    expect(src).toMatch(/act: `draft-withdraw:\$\{d\.id\}`, ref: objRef\(d\.kind, d\.name \?\? ''\), by: d\.author/);
    expect(src).toMatch(/actMay\(`draft-withdraw:\$\{d\.id\}`, objRef\(d\.kind, d\.name \?\? ''\), \{ by: d\.author \}\)/);
  });
  it('every call site that keeps a draft, data/ included, names its source and base (object + source + base)', () => {
    // every .ts and .svelte file of the app, the data layer too (cfSave, edSaveCode, the canvas and the map's replace): a call
    // of the one store's save or replace carries base and source; SaveOpts and replace's record also require them by type
    const APP = join(__dirname, '..', '..');
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : walk(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
    const calls = walk(APP).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/\b(?:store|drafts|draftStore)\.(save|replace)(?:<[^>]*>)?\(([^;\n]*)/g)].map((m) => ({ at: `${f.slice(APP.length)}: ${m[0].slice(0, 90)}`, fn: m[1], args: m[2] })));
    expect(calls.map((c) => c.at).join('\n'), 'the data layer is walked').toMatch(/data\/api\/arrives\.ts: drafts\.save\('wizard'/);
    const bad = calls.filter((c) => !/\bsource: /.test(c.args) || (c.fn === 'save' && !/\{ base: \{ rev: /.test(c.args)) || (c.fn === 'replace' && !/\brev: /.test(c.args) && !/\bnull\)/.test(c.args)));
    expect(bad.map((c) => c.at)).toEqual([]);
  });
});
