// R18-11 (RC60): one failed read on Home is that part's notice, never the whole page. Rejecting only the attention read
// replaced Home with the raw error; now Home draws with the attention list cut short (unknown) and names the part it missed.
import { describe, it, expect, vi } from 'vitest';
vi.mock('../../data/shell/home.ts', async (orig) => ({ ...(await orig<object>()), fleetMapRead: async () => ({ groups: [] }), homeExtra: () => ({}), readAttention: () => Promise.reject(new TypeError('Failed to fetch')), attentionTally: () => Promise.reject(new TypeError('Failed to fetch')) }));
import { pages } from './index.ts';

describe('Home reads each part on its own (R18-11)', () => {
  it.each(['', 'full=1'])('a failed attention read (%s) is a missing part, the page still draws', async (q) => {
    const r = { path: '/', seg: [], query: new URLSearchParams(q) };
    const p = await pages[0].load!(r);
    expect(p.missing).toEqual(['the problems beside the map']);
    expect(p.attention.truncated, 'a list Pacto could not read is cut short, never "no problem"').toBe(true);
    expect(p.attention.meta.completeness).toBe('unknown');
  });
});
