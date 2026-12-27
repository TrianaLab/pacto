// The one publish-readiness verdict (cold test 5, rule a): the worst finding sets it, a next step never lowers it, and
// no ready verdict ever sits beside a warning or a problem.
import { describe, it, expect } from 'vitest';
import { readiness } from './readiness.ts';

describe('readiness', () => {
  it('is ready only with no finding', () => {
    const r = readiness([]);
    expect(r.state).toBe('ok');
    expect(r.text).toBe('Ready to publish: Pacto checked the change and found no problem.');
  });
  it('a warning makes it warn, never ready', () => {
    const r = readiness([{ code: 'W', text: 'a warning' }]);
    expect(r.state).toBe('warn');
    expect(r.text).toBe('You can publish, but read the warnings listed here first.');
  });
  it('R15-fields: only the plan\'s refusal makes it blocked; a finding of the page warns', () => {
    expect(readiness([{ code: 'W', text: 'a warning' }]).state).toBe('warn');
    const r = readiness([{ code: 'W', text: 'a warning' }], true);
    expect(r.state, 'a refusal is a problem').toBe('blocked');
    expect(r.text).toBe('Not ready to publish: fix the problems listed here first.');
    expect(r.findings.map((f) => f.code)).toEqual(['W']);
  });
  it('r5 C2: a next step is listed apart and never lowers the verdict', () => {
    const r = readiness([{ code: 'PROVISIONING_NONCONFORMANT', text: 'After publishing, approve 1.9.0 into test, then prod.', next: true }]);
    expect(r.state).toBe('ok');
    expect(r.findings).toEqual([]);
    expect(r.next.map((x) => x.code)).toEqual(['PROVISIONING_NONCONFORMANT']);
  });
  it('says each finding once', () => {
    const w = { code: 'W', text: 'same' };
    expect(readiness([w, { ...w }]).findings).toHaveLength(1);
  });
});
