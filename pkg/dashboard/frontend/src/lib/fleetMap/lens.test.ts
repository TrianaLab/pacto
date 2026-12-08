import { describe, it, expect } from 'vitest';
import { edgeVisible, groupCount, nodeVisibility, ribbonCount, type Lens, type MapEdge, type MapGroup, type MapNode } from './lens';
import { placeNodes } from './render';
import { mapAnswer, nodesPage } from './testkit';

const LENSES: readonly Lens[] = ['both', 'expected', 'observed'];
const node = (over: Partial<MapNode>): MapNode => ({ key: 'k', name: 'k', x: 0, y: 0, ...over });
const edge = (over: Partial<MapEdge>): MapEdge => ({ from: 0, to: 1, ...over });

describe('fleet map lens', () => {
  it('lens never moves a node', () => {
    const a = mapAnswer();
    const g = a.groups![0];
    const page = { group: g.key, total: 4, complete: true, edges: [],
      nodes: nodesPage(g.key, [{ match: 'matched' }, { inferred: true, match: 'observed-only' }, { match: 'insufficient' }, { match: 'expected-only' }]).nodes! };
    const at = LENSES.map((l) => placeNodes(g, page, l).map((p) => [p.node.key, p.x, p.y]));
    expect(at[1]).toEqual(at[0]);
    expect(at[2]).toEqual(at[0]);
    // Only visibility differs.
    expect(LENSES.map((l) => placeNodes(g, page, l).map((p) => p.vis))).toEqual([[1, 1, 1, 1], [1, 0, 1, 1], [1, 1, 2, 0]]);
  });

  it('expected lens hides inferred', () => {
    expect(nodeVisibility(node({ inferred: true }), 'expected')).toBe(0);
    expect(nodeVisibility(node({ inferred: true }), 'both')).toBe(1);
    expect(nodeVisibility(node({ match: 'expected-only' }), 'expected')).toBe(1);
    expect(edgeVisible(edge({ inferred: true, difference: 'observed-not-expected' }), 'expected')).toBe(false);
    expect(edgeVisible(edge({ difference: 'observed-not-expected' }), 'expected')).toBe(false);
    expect(edgeVisible(edge({ difference: 'insufficient' }), 'expected')).toBe(true);
    expect(edgeVisible(edge({ difference: 'expected-not-observed' }), 'expected')).toBe(true);
  });

  it('observed lens ghosts insufficient and hides expected-only', () => {
    expect(nodeVisibility(node({ match: 'insufficient' }), 'observed')).toBe(2);
    expect(nodeVisibility(node({ match: 'expected-only' }), 'observed')).toBe(0);
    expect(nodeVisibility(node({ external: true, match: 'insufficient' }), 'observed')).toBe(1);
    expect(nodeVisibility(node({ inferred: true, match: 'observed-only' }), 'observed')).toBe(1);
    expect(edgeVisible(edge({ difference: 'expected-not-observed' }), 'observed')).toBe(false);
    expect(edgeVisible(edge({ difference: 'insufficient' }), 'observed')).toBe(false);
    expect(edgeVisible(edge({ difference: 'matched' }), 'observed')).toBe(true);
    expect(edgeVisible(edge({ inferred: true, difference: 'observed-not-expected' }), 'observed')).toBe(true);
    // A runtime-inferred call has no difference, but the ribbons count it observed-only.
    expect(edgeVisible(edge({ inferred: true, match: 'observed-only' }), 'observed')).toBe(true);
    expect(edgeVisible(edge({ inferred: true, match: 'observed-only' }), 'expected')).toBe(false);
  });

  it('an environment group counts its targets under the observed lens', () => {
    const g = { ...mapAnswer().groups![0], kind: 'environment', services: 5, match: { ...mapAnswer().groups![0].match, services: { matched: 5, expectedOnly: 7 } } } as MapGroup;
    expect(groupCount(g, 'observed')).toBe(5);
    expect(groupCount({ ...g, kind: 'domain' }, 'observed')).toBe(0);
  });

  it('the external group counts the external systems it opens to (home-14)', () => {
    const a = mapAnswer();
    const ext = { ...a.groups![0], key: '(external)', label: 'External systems', kind: 'external', services: 0, inferred: 0, externals: 9 } as MapGroup;
    expect(LENSES.map((l) => groupCount(ext, l))).toEqual([9, 9, 9]);
  });

  it('counts ribbons and groups per lens from the answer, so a lens switch never refetches', () => {
    const a = mapAnswer();
    const r = a.ribbons![0];
    expect(LENSES.map((l) => ribbonCount(r, l))).toEqual([4, 3, 3]);
    const g = a.groups![0];
    expect(LENSES.map((l) => groupCount(g, l))).toEqual([5, 4, 5]);
  });

});

