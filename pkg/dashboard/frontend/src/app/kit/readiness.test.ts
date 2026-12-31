// The one publish-readiness verdict (cold test 5, rule a): the worst finding sets it, a next step never lowers it, and
// no ready verdict ever sits beside a warning or a problem.
import { describe, it, expect } from 'vitest';
import { readiness } from './readiness.ts';
import { fromServer } from '../data/served.ts';

const w = (text: string) => fromServer({ code: 'W', message: text });

describe('readiness', () => {
  it('is ready only with no finding', () => {
    const r = readiness([]);
    expect(r.state).toBe('ok');
    expect(r.text).toBe('Ready to publish: Pacto checked the change and found no problem.');
  });
  it('a warning makes it warn, never ready', () => {
    const r = readiness([w('a warning')]);
    expect(r.state).toBe('warn');
    expect(r.text).toBe('You can publish, but read the warnings listed here first.');
  });
  it('R15-fields: only the plan\'s refusal makes it blocked; a finding of the page warns', () => {
    expect(readiness([w('a warning')]).state).toBe('warn');
    const r = readiness([w('a warning')], true);
    expect(r.state, 'a refusal is a problem').toBe('blocked');
    expect(r.text).toBe('Not ready to publish: fix the problems listed here first.');
    expect(r.findings.map((f) => f.code)).toEqual(['W']);
  });
  it('r5 C2: a next step is listed apart and never lowers the verdict', () => {
    const r = readiness([], false, [{ code: 'deliver', text: 'After publishing, approve 1.9.0 into test, then prod.' }]);
    expect(r.state).toBe('ok');
    expect(r.findings).toEqual([]);
    expect(r.next.map((x) => x.code)).toEqual(['deliver']);
  });
  it('R15-fields: a finding says the served words and next step', () => {
    const f = fromServer({ code: 'NoBackup', message: 'raw', person: 'postgresql keeps no backup in prod.', next: 'Add a backup.' }, { act: 'Add a backup', href: '#/x' });
    expect(readiness([f]).findings[0]).toMatchObject({ code: 'NoBackup', text: 'postgresql keeps no backup in prod.', fix: 'Add a backup.', act: 'Add a backup', href: '#/x' });
    expect(fromServer({ code: 'C', message: 'only the message' }).text).toBe('only the message');
  });
  it('says each finding once', () => {
    expect(readiness([w('same'), w('same')]).findings).toHaveLength(1);
  });
});
