import { describe, it, expect } from 'vitest';
import { trackParams, unknownParams, without, newRead, refuseParam, refusedParams } from './urlParams.ts';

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

// RC52: the record is per page, the shell's keys and a refused identity are judged apart, a refused value is said
describe('per-page record', () => {
  it('reports a name another page read once a new page starts', () => {
    trackParams();
    new URLSearchParams('dep=x').get('dep');
    expect(unknownParams('#/services/a?dep=x')).toEqual([]);
    newRead(true);
    expect(unknownParams('#/services/a?dep=x&drill=y&show=all')).toEqual(['dep']);
  });
  it('reports ?as= only when the host refused it as a person', () => {
    newRead(true);
    expect(unknownParams('#/?as=static', false)).toEqual([]);
    expect(unknownParams('#/?as=static', true)).toEqual(['as']);
  });
  it('keeps a refused value until the next read', () => {
    newRead(true);
    refuseParam('metric', 'it shows every change');
    expect(refusedParams('#/metrics/runs?metric=bogus')).toEqual([['metric', 'it shows every change']]);
    newRead(false);
    expect(refusedParams('#/metrics/runs?metric=bogus')).toEqual([]);
  });
  // r5-shell UC-AUDIT: the notice's own link dropped ?focus=, the Audit log kept its read, and the notice stayed, saying
  // the focus "" it no longer had
  it('says a refused value only while the address still asks for it', () => {
    newRead(true);
    refuseParam('focus', 'no record with that id is in the Audit log');
    expect(refusedParams('#/audit?focus=sha256:deadbeef')).toEqual([['focus', 'no record with that id is in the Audit log']]);
    expect(refusedParams('#/audit')).toEqual([]);
    expect(refusedParams('#/audit?show=all')).toEqual([]);
  });
});
