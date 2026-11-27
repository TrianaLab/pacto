import { describe, it, expect } from 'vitest';
import type { HistoryWindow, RevisionCompare } from './api.ts';
import { anchors, binsOf, compareSections, compareSummary, groupModel, groupOf, orderPicks, parseCompare, runningSide, spanOf, stripModel, stripSummary } from './history.ts';

const iso = (d: number) => new Date(Date.UTC(2026, 0, 1) + d * 86_400_000).toISOString().replace('.000', '');

/** win is a history of n daily revisions in ten bins, marks every tenth day. */
function win(n = 100, over: Partial<HistoryWindow> = {}): HistoryWindow {
  const bins = Array.from({ length: 10 }, (_, i) => ({ start: iso((i * n) / 10), end: iso(((i + 1) * n) / 10), revisions: n / 10, unknown: i % 2, breaking: i === 3 ? 1 : 0 }));
  return {
    service: { kind: 'service', key: 'svc' } as HistoryWindow['service'],
    revisions: n, matching: n, bins,
    ticks: [{ key: 'r0', version: '1.0.0', at: iso(0) }, { key: 'r50', version: '2.0.0', at: iso(50) }],
    marks: [
      { key: 'r30', version: '1.3.0', at: iso(30), class: 'breaking' },
      { key: 'u1', version: '1.4.0', at: iso(40), class: 'unknown' },
      { key: 'u2', version: '1.4.1', at: iso(40.5), class: 'unknown' },
      { key: 'u3', version: '1.9.0', at: iso(90), class: 'potential' },
    ],
    running: [{ key: 'r98', version: '2.4.8', at: iso(98), environment: 'staging', targets: 2 }, { key: 'r90', version: '2.4.0', at: iso(90), environment: 'prod-eu', targets: 3 }],
    anchors: { latest: { key: 'r99', version: '2.4.9' }, first: { key: 'r0', version: '1.0.0' }, lastBreaking: { key: 'r30', version: '1.3.0' } },
    groups: [
      { label: '2.4', steps: [{ key: 'r99', version: '2.4.9', at: iso(99), class: 'compatible' }, { key: 'r95', version: '2.4.5', at: iso(95), class: 'compatible', folded: 4, through: { key: 'r98', version: '2.4.8', at: iso(98) } }, { key: 'r94', version: '2.4.4', at: iso(94), class: 'unknown' }] },
      { label: '1.3', steps: [{ key: 'r30', version: '1.3.0', at: iso(30), class: 'breaking' }] },
    ],
    completeness: 'complete',
    meta: { asOf: iso(100), completeness: 'complete' } as HistoryWindow['meta'],
    ...over,
  } as HistoryWindow;
}

describe('history models', () => {
  it('reads A..B and refuses a half', () => {
    expect(parseCompare('1.2.0..latest')).toEqual({ a: '1.2.0', b: 'latest' });
    expect(parseCompare('running:prod-eu..2.0.0')).toEqual({ a: 'running:prod-eu', b: '2.0.0' });
    for (const bad of ['', '1.2.0', '..x', 'x..']) expect(parseCompare(bad)).toBeNull();
  });

  it('places bins, ticks and marks on the span and thins unknown marks to one per 12px', () => {
    const m = stripModel(win(), 1200); // 12px = 1% of the width; the two unknowns sit 0.5% apart
    expect(m.bars).toHaveLength(10);
    expect(m.bars[0].x).toBe(0);
    expect(m.ticks.map((t) => [t.label, t.x])).toEqual([['v1', 0], ['v2', 50]]);
    expect(m.marks.map((x) => x.key)).toEqual(['r30', 'u1', 'u3']);
    expect(stripModel(win(), 100).marks.map((x) => x.key), 'a breaking mark is never thinned').toContain('r30');
    expect(stripModel(win(), 40).ticks.map((t) => [t.label, t.align]), 'a crowded tick keeps its line, not its label').toEqual([['v1', 'start'], ['', 'middle']]);
    expect(stripModel({ ...win(), ticks: [{ key: 'z', version: '3.0.0', at: iso(100) }] } as never, 1200).ticks[0].align).toBe('end');
  });

  it('says the strip in words with singular grammar', () => {
    expect(stripSummary(win())).toBe('100 revisions from 2026-01-01 to 2026-04-11: 2 major releases, 1 breaking (✕), 5 unknown (?, drawn at most once per 12 px).');
    const one = win(10, { ticks: [{ key: 'r0', version: '1.0.0', at: iso(0) }], undated: 1, revisions: 1 });
    expect(stripSummary(one)).toMatch(/^1 revision from .*1 major release,.* 1 revision no source dated/);
  });

  it('turns a brush into a span and back', () => {
    const w = win();
    const s = spanOf(w, 5, 2);
    expect(s).toEqual({ since: iso(20), until: iso(60) });
    expect(binsOf(w, s.since, s.until)).toEqual([2, 5]);
    expect(binsOf(w, '', s.until)).toBeNull();
  });

  it('rows a group with its revisions, dates and problems', () => {
    const g = groupModel(win().groups![0]);
    expect(g).toMatchObject({ title: '2.x › 2.4', words: '6 revisions', from: '2026-04-05', to: '2026-04-10', unknown: 1, breaking: 0 });
    expect(groupModel({ label: 'main', steps: [{ key: 'k', class: 'initial' }] } as never).words).toBe('1 revision');
    expect(groupOf(win(), 'r30')).toBe('1.3');
    expect(groupOf(win(), 'nope')).toBe('');
  });

  it('orders two picks older first and names production and the anchors', () => {
    expect(orderPicks(win(), '2.4.9', '1.3.0')).toEqual(['1.3.0', '2.4.9']);
    expect(orderPicks(win(), '1.3.0', '2.4.9')).toEqual(['1.3.0', '2.4.9']);
    expect(runningSide(win())).toEqual({ spec: 'running:prod-eu', environment: 'prod-eu' });
    expect(runningSide(win(10, { running: [] })).spec).toBe('');
    const a = anchors(win());
    expect(a.map((x) => [x.id, x.jump])).toEqual([['running', '2.4.0'], ['last-breaking', '1.3.0'], ['first', '1.0.0'], ['since-visit', '']]);
    expect(a[3].why).toMatch(/last visit/);
  });

  it('groups compare changes by category and says the rest in one line', () => {
    const c = {
      classification: 'BREAKING', steps: 4,
      changes: [
        { category: 'operations', path: 'openapi.paths./a', type: 'removed', classification: 'BREAKING', introducedBy: { key: 'r3', version: '1.3.0' } },
        { category: 'configuration', path: 'configurations[0].x', type: 'added', classification: 'NON_BREAKING' },
      ],
    } as unknown as RevisionCompare;
    const { sections, none } = compareSections(c);
    expect(sections.map((s) => s.id)).toEqual(['operations', 'configuration']);
    expect(none).toContain('guarantees');
    expect(compareSummary(c)).toBe('4 revisions walked between them, overall breaking, 2 changes, 1 breaking, 1 with an unknown origin.');
  });
});
