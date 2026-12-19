import { describe, it, expect } from 'vitest';
import { overlaps, overlapArea, Occupancy, type Rect } from './collide.ts';

describe('collide', () => {
  it('counts shared area, and boxes that only touch do not overlap', () => {
    expect(overlaps([0, 0, 10, 10], [10, 0, 20, 10])).toBe(false);
    expect(overlaps([0, 0, 10, 10], [9, 9, 20, 20])).toBe(true);
    expect(overlapArea([0, 0, 10, 10], [5, 5, 20, 20])).toBe(25);
    expect(overlapArea([0, 0, 10, 10], [11, 0, 20, 10])).toBe(0);
  });

  it('holds boxes across cells, refuses an overlapping one and one past the canvas edge', () => {
    const o = new Occupancy(200, 100, 16);
    expect(o.tryAdd([10, 10, 90, 30])).toBe(true); // spans several cells
    expect(o.tryAdd([80, 20, 120, 40])).toBe(false);
    expect(o.count([0, 0, 200, 100])).toBe(1); // one box, however many cells it spans
    expect(o.area([80, 20, 120, 40])).toBe(100);
    expect(o.tryAdd([190, 0, 210, 10])).toBe(false);
    expect(o.tryAdd([-1, 50, 10, 60])).toBe(false);
    expect(o.tryAdd([90, 10, 120, 30])).toBe(true); // touching is free
  });

  it('counts up to stop + 1 when asked to stop', () => {
    const o = new Occupancy(200, 100, 16);
    for (const r of [[10, 10, 90, 30], [0, 0, 5, 5], [0, 0, 6, 6]] as Rect[]) o.add(r);
    expect(o.count([0, 0, 200, 100], 1)).toBe(2);
    expect(o.count([0, 0, 200, 100])).toBe(3);
  });

  it('agrees with a plain scan over many random boxes', () => {
    let seed = 7; const rnd = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
    const o = new Occupancy(1000, 1000), held: Rect[] = [];
    for (let i = 0; i < 400; i++) {
      const x = rnd() * 950, y = rnd() * 950, r: Rect = [x, y, x + 5 + rnd() * 45, y + 5 + rnd() * 45];
      expect(o.tryAdd(r)).toBe(held.every((q) => !overlaps(r, q)) && r[2] <= 1000 && r[3] <= 1000);
      if (held.every((q) => !overlaps(r, q)) && r[2] <= 1000 && r[3] <= 1000) held.push(r);
    }
    for (let i = 0; i < held.length; i++) for (let j = i + 1; j < held.length; j++) expect(overlaps(held[i], held[j])).toBe(false);
  });
});
