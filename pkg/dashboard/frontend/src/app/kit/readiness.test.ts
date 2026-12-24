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
    expect(r.text).toBe('You can publish, but read this warning first.');
  });
  it('a blocking finding or a refusal makes it blocked, the blocking finding first', () => {
    const r = readiness([{ code: 'W', text: 'a warning' }, { code: 'B', text: 'broken', block: true }, { code: 'B2', text: 'broken too', block: true }]);
    expect(r.state).toBe('blocked');
    expect(r.text).toBe('Not ready to publish: fix these 2 problems first.');
    expect(r.findings.map((f) => f.code)).toEqual(['B', 'B2', 'W']);
    expect(readiness([], 1).state, 'a refusal is a problem').toBe('blocked');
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

// R11-06 (RC02): a person who can only send the change for review never reads "Ready to publish"
import { it as it2, expect as expect2 } from 'vitest';
it2('a proposal is ready to send, for the team that publishes it', () => {
  expect2(readiness([], 0, 'platform').text).toBe('Ready to send: Pacto checked the change and found no problem. Team platform reviews and publishes it.');
  expect2(readiness([{ code: 'W', text: 'w' }], 0, 'platform').text).toMatch(/^You can send it, but/);
  expect2(readiness([]).text).toMatch(/^Ready to publish/);
});
