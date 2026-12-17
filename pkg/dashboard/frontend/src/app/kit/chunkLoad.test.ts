import { describe, it, expect, vi, beforeEach } from 'vitest';
import { isChunkError, pageError, UPDATED } from './chunkLoad.ts';

describe('chunk load rule (cold test 7, B2)', () => {
  beforeEach(() => sessionStorage.clear());
  it('recognises every browser wording and nothing else', () => {
    expect(isChunkError(new TypeError('Failed to fetch dynamically imported module: https://x/assets/entity-DXCW-HzO.js'))).toBe(true);
    expect(isChunkError(new TypeError('Importing a module script failed.'))).toBe(true);
    expect(isChunkError(new Error('error loading dynamically imported module'))).toBe(true);
    expect(isChunkError(new Error('Pacto did not answer'))).toBe(false);
  });
  it('reloads once silently, then says Pacto was updated, never the raw text', () => {
    const reload = vi.fn();
    vi.stubGlobal('location', { ...location, reload });
    const e = new TypeError('Failed to fetch dynamically imported module: x.js');
    expect(pageError(e)).toBe('');
    expect(reload).toHaveBeenCalledTimes(1);
    expect(pageError(e)).toBe(UPDATED);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(pageError(new Error('boom'))).toBe('boom');
    vi.unstubAllGlobals();
  });
});
