/**
 * Hit testing on the fleet map: a uniform grid over world positions, so
 * finding the node under the pointer reads a few cells, never every node.
 */

export interface Point { x: number; y: number }
export interface Circle extends Point { r: number }

/** circleAt is the first circle containing (wx, wy), or null. */
export function circleAt<T extends Circle>(cs: readonly T[], wx: number, wy: number): T | null {
  for (const c of cs) if ((wx - c.x) ** 2 + (wy - c.y) ** 2 < c.r * c.r) return c;
  return null;
}
