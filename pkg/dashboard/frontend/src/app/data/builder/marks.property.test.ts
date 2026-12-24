// R9-31 (RC40): a caption says what its marks draw. The run strip's caption counts exactly the marks drawn (the newest
// 60), each word as many times as its mark is drawn, so six bare marks never stand without their words.
import { describe, it, expect } from 'vitest';
import { runStripSaid } from './reads.ts';

describe('R9-31: the run strip caption counts its drawn marks (RC40)', () => {
  it.each([0, 1, 6, 60, 75])('%i runs', (n) => {
    const words = ['checked', 'blocked', 'not verified'];
    const rows = Array.from({ length: n }, (_, i) => ({ word: words[i % 3] }));
    const said = runStripSaid(rows);
    if (!n) return expect(said).toBe('');
    const drawn = Math.min(n, 60);
    expect(said.startsWith(`${drawn} ${drawn === 1 ? 'run' : 'runs'}`)).toBe(true);
    const counts = [...said.matchAll(/(\d+) (checked|blocked|not verified)/g)].reduce((a, m) => a + Number(m[1]), 0);
    expect(counts).toBe(drawn);
  });
});
