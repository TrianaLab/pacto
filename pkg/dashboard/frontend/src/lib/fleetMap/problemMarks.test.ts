// R17-21: a service with a problem keeps its mark with no mode, in the Problems mode and under the blast of a highlighted
// item (the list beside the map lights its first problem on arrival): the failing services never fade to grey dots under
// their group's ✕ ▲.
import { it, expect } from 'vitest';
import { nodeEmphasis } from './modes';
import type { MapNode } from './lens';

it('keeps every problem marked under the blast and the Problems mode', () => {
  const n = (key: string, severity?: string) => ({ key, name: key, severity }) as unknown as MapNode;
  const blast = { kind: 'blast' as const, nodes: new Set(['lit']) };
  for (const m of [null, blast, { kind: 'problems' as const }]) {
    expect(nodeEmphasis(n('a', 'error'), m), `${m?.kind ?? 'no mode'}: an error`).toBe(true);
    expect(nodeEmphasis(n('b', 'warning'), m), `${m?.kind ?? 'no mode'}: a warning`).toBe(true);
  }
  expect(nodeEmphasis(n('c'), blast), 'a fine service outside the blast is context').toBe(false);
  expect(nodeEmphasis(n('lit'), blast)).toBe(true);
});
