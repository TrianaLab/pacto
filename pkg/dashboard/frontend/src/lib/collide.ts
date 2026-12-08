// Collision avoidance shared by every diagram (the R2-FE layout amendment): the fleet map's labels, the focus view's
// edge labels and Delivery's and Build's gate markers place their boxes through it, so "never overlap" is one rule.
// A box is a screen rectangle [left, top, right, bottom]; two boxes that only touch do not overlap.

export type Rect = [number, number, number, number];

/** overlaps reports whether a and b share any area. */
export const overlaps = (a: Rect, b: Rect): boolean => a[0] < b[2] && a[2] > b[0] && a[1] < b[3] && a[3] > b[1];

/** overlapArea is the area a and b share, 0 when they do not overlap. */
export const overlapArea = (a: Rect, b: Rect): number => Math.max(0, Math.min(a[2], b[2]) - Math.max(a[0], b[0])) * Math.max(0, Math.min(a[3], b[3]) - Math.max(a[1], b[1]));

/** Occupancy holds placed boxes in a grid of cells, so a frame of thousands of labels asks only its neighbours. */
export class Occupancy {
  private m = new Map<number, Rect[]>();
  /** w and h bound the canvas: tryAdd refuses a box that crosses its edge. */
  constructor(private w = Infinity, private h = Infinity, private cell = 64) {}
  private cells(r: Rect, f: (k: number) => void) {
    const c = this.cell;
    for (let x = Math.floor(r[0] / c); x <= Math.floor(r[2] / c); x++) for (let y = Math.floor(r[1] / c); y <= Math.floor(r[3] / c); y++) f(x * 100000 + y);
  }
  // near is the held boxes r overlaps, the search stopped once it holds more than stop: a crowded canvas holds thousands
  // of dots, and a box that overlaps one is refused whatever else it overlaps.
  private near(r: Rect, stop = Infinity): Set<Rect> {
    const seen = new Set<Rect>(), c = this.cell;
    for (let x = Math.floor(r[0] / c); x <= Math.floor(r[2] / c); x++) {
      for (let y = Math.floor(r[1] / c); y <= Math.floor(r[3] / c); y++) {
        for (const q of this.m.get(x * 100000 + y) ?? []) if (overlaps(r, q) && seen.add(q).size > stop) return seen;
      }
    }
    return seen;
  }
  /** count is how many held boxes r overlaps, counted up to stop + 1. */
  count(r: Rect, stop = Infinity): number { return this.near(r, stop).size; }
  /** area is the area r shares with the held boxes, summed. */
  area(r: Rect): number { let a = 0; for (const q of this.near(r)) a += overlapArea(r, q); return a; }
  free(r: Rect): boolean { return this.count(r, 0) === 0; }
  add(r: Rect): void { this.cells(r, (k) => { const a = this.m.get(k); if (a) a.push(r); else this.m.set(k, [r]); }); }
  /** tryAdd holds r when it is inside the canvas and overlaps no held box, and says whether it did. */
  tryAdd(r: Rect): boolean {
    if (r[0] < 0 || r[1] < 0 || r[2] > this.w || r[3] > this.h || !this.free(r)) return false;
    this.add(r);
    return true;
  }
}
