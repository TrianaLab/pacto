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
    for (let i = 0; i < 2; i++) store.save(kind, 'x', { name: 'x', scope: 'orders', by: 'alice', nodes: [{ kind: 'service', name: 'orders', pub: true }], v: i }, { rev: 'r1' }, undefined, 'src');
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
    store.save('wizard', 'offer', { name: 'a' }, { rev: '' }, undefined, 's');
    const first = store.read('wizard', 'offer')!;
    const since = store.startedAt(first);
    store.save('wizard', 'offer', { name: 'b' }, { rev: '' }, undefined, 's');
    expect(store.startedAt(store.read('wizard', 'offer')!)).toBe(since);
    saveCanvas(gpCanvas('cv1', 'p', 'g'));
    expect(localAt({ build: true }, 'alice').find((x) => x.kind === 'canvas')?.at).toBe(Date.parse('2026-12-24T08:00:00Z'));
  });
  it('a page counts only the drafts it lists; the rest are named elsewhere, never in its figure', () => {
    store.save('wizard', 'offer', { goal: 'offer', name: 's3-bucket' }, { rev: '' }, undefined, 'run:s3');
    const l = { drafts: [{ id: 'd1', kind: 'service', name: 'payments-webhooks', author: 'bob' }] } as never;
    const at = pendingAt(l, { kind: 'service', name: 'payments-webhooks' }, localAt({ kind: 'service', name: 'payments-webhooks' }, 'alice'), 'alice')!;
    expect(at.total).toBe(1);
    expect(at.elsewhere.map((x) => x.title).join()).toMatch(/s3-bucket/);
  });
  it('every list of drafts in this browser offers Discard through the one removal, and its heading figure is keyed', () => {
    const src = readFileSync(join(__dirname, '..', '..', 'kit', 'PendingDrafts.svelte'), 'utf8');
    expect(src).toMatch(/data-draft-discard=\{l\.key\}[^>]*onclick=\{\(\) => removeDraft\(/);
    expect(src).toMatch(/figAttrs\('drafts\.pending'/);
    expect(src, 'the heading counts this page only, never "N of all"').not.toMatch(/at\.all > at\.total/);
  });
  it('no draft-creating call site outside data/ keeps a draft without its source (object + source + base)', () => {
    const APP = join(__dirname, '..', '..');
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['data', '__snapshots__', 'testdata'].includes(f) ? [] : walk(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
    const bad = walk(APP).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/\b(?:store|drafts|draftStore)\.save\(([^;\n]*)\)/g)].filter((m) => !/\{ rev: [^}]*\}, [^,]+, [^,]+(, [^,]+)?$/.test(m[1].trim())).map((m) => `${f.slice(APP.length)}: ${m[0].slice(0, 80)}`));
    expect(bad).toEqual([]);
  });
});
