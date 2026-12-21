import { describe, it, expect } from 'vitest';
import { trackParams, unknownParams, without } from './urlParams.ts';

// U26 (RC24): a parameter nothing read is reported, a read one and a boot switch never are
describe('unknownParams', () => {
  it('names what no read asked for and builds the address without it', () => {
    trackParams();
    new URLSearchParams('svc=a').get('svc');
    expect(unknownParams('#/services/a?svc=a&dep=b&live=0')).toEqual(['dep']);
    expect(without('#/services/a?svc=a&dep=b', ['dep'])).toBe('#/services/a?svc=a');
    expect(without('#/x?dep=b', ['dep'])).toBe('#/x');
    expect(unknownParams('#/x')).toEqual([]);
  });
});
