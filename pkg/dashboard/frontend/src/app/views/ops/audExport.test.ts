// R5-07 (RC12) and R5-16 (RC33): the export toast counts the rows of the file it wrote, and the file name carries every
// filter of the one filter list (AUD_KEYS), so neither can drift from what was exported
import { describe, it, expect } from 'vitest';
import { fileRows, AUD_KEYS } from '../../data/api/ops.ts';
import { audFile } from './ops.ts';

describe('audit export', () => {
  it('counts the file, not a header', () => {
    expect(fileRows('a,b\n1,2\n3,4\n', 'csv')).toBe(2);
    expect(fileRows('a,b\n"x\ny",2\n', 'csv')).toBe(1);
    expect(fileRows('{}\n{}\n\n', 'ndjson')).toBe(2);
    expect(fileRows('a,b\n', 'csv')).toBe(0);
  });
  it('names the file from every filter', () => {
    for (const [k] of AUD_KEYS) {
      const f = audFile(new URLSearchParams({ [k]: 'prod' }), 'csv', new Date('2026-12-01T00:00:00Z'));
      expect(f, k).toMatch(/prod/);
    }
    expect(audFile(new URLSearchParams({ range: '7d' }), 'csv')).toMatch(/range-7d/);
  });
});

import { it as itScope, expect as exScope } from 'vitest';
itScope('R6-40: the file name names the scope it was read in, the default team too, and a group scope', () => {
  exScope(audFile(new URLSearchParams({ show: 'all' }), 'csv')).toMatch(/showing-all/);
  exScope(audFile(new URLSearchParams({ scope: 'domain payments' }), 'csv')).toMatch(/scope-domain-payments/);
  exScope(audFile(new URLSearchParams({}), 'csv')).toMatch(/_showing-/);
});
