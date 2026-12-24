// R11-06 (RC64): the platform map's planned change holds only what the person changed. A clean profile has no draft and no
// change; a draft loaded and saved without an edit writes the published document byte for byte, whatever order the server
// wrote its keys or a ladder's rules in (Go marshals maps sorted); and one edit is said once, never with phantom lines.
import { describe, it, expect, beforeEach } from 'vitest';
import { mapOf, edLoad, edSave, edGraph, mapDoc, type PlatformMap } from '../api/arrives.ts';
import { mapItems } from './mapReview.ts';
import { canon } from '../plain.ts';
import * as drafts from '../draftStore.ts';

const meta = { asOf: '2026-12-24T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['test', 'prod', 'staging'], environmentTiers: {}, environments: [], ladders: [], ...meta };
// the demo's platform map as the registry serves it: every object's keys sorted, as Go writes them
const sorted = (v: unknown): unknown => JSON.parse(canon(v));
const DOC = sorted({
  environments: [{ name: 'test', offerings: ['postgresql'] }, { name: 'prod', upstreams: ['test', 'staging'] }, { name: 'staging' }],
  ladders: [{ name: 'main', path: ['test', 'prod'], gates: { 'test>prod': ['check', 'person'] } }, { name: 'edge', path: ['staging', 'prod'] }],
  assignments: [{ ladder: 'main', default: true }, { ladder: 'edge', label: 'tier=edge' }, { ladder: 'edge', domain: 'loyalty' }, { ladder: 'main', team: 'growth' }],
}) as Record<string, unknown>;
const RULES = { main: { k: 'default' as const }, edge: { k: 'label' as const, v: 'tier=edge' } };
const map = (doc = DOC): NonNullable<PlatformMap> => ({ ...mapOf(ENV as never, '', doc), doc, rules: RULES });

describe('the platform map draft round-trips (R11-06)', () => {
  beforeEach(() => localStorage.clear());
  it('a clean profile has no draft and no change', () => {
    const m = map();
    const d = edLoad(m);
    expect(drafts.all()).toEqual([]);
    expect(mapItems(m, d)).toEqual([]);
  });
  it('a draft saved with no edit writes the published document and says nothing', () => {
    const m = map();
    const d = edLoad(m); edSave(d);
    expect(canon(mapDoc(edGraph(m, d), d))).toBe(canon(DOC));
    expect(mapItems(m, d)).toEqual([]);
  });
  it('one edit is one change, never the ladders it did not touch', () => {
    const m = map();
    const d = edLoad(m);
    d.ladders.find((l) => l.name === 'edge')!.rule = { k: 'domain', v: 'payments' };
    edSave(d);
    const items = mapItems(m, d);
    expect(items.map((x) => x.of)).toEqual(['ladder:edge']);
  });
});
