// R9-31 (RC40): a caption says what its marks draw. The run strip's caption names every word its drawn marks (the newest
// 60) carry, so six bare marks never stand without their words; it counts none of them (convergence round 2: a figure is
// served, never a client count of drawn rows).
import { describe, it, expect } from 'vitest';
import { runStripSaid } from './reads.ts';

describe('R9-31: the run strip caption names its drawn marks (RC40)', () => {
  it.each([0, 1, 6, 60, 75])('%i runs', (n) => {
    const words = ['checked', 'blocked', 'not verified'];
    const rows = Array.from({ length: n }, (_, i) => ({ word: words[i % 3] }));
    const said = runStripSaid(rows);
    if (!n) return expect(said).toBe('');
    const drawn = rows.slice(0, 60);
    for (const w of new Set(drawn.map((r) => r.word))) expect(said, `names ${w}`).toContain(w);
    expect(said, 'no figure in the words').not.toMatch(/\d/);
  });
});
