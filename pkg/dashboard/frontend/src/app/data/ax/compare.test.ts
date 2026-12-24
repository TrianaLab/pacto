// R8-18 (RC56): the one compare component's class rules. Every classification maps to one chip tone and only a breaking
// change reads red; every contract key reads as words, never a raw dotted path.
import { describe, it, expect } from 'vitest';
import { changeTone } from './figures.ts';
import { pathWords } from '../../views/changes/changes.ts';

describe('the compare reads each change as itself (R8-18)', () => {
  it('red only for a breaking change, whatever section it sits in', () => {
    for (const section of ['add', 'chg', 'del', 'unk'])
      for (const classification of ['NON_BREAKING', 'POTENTIAL_BREAKING', 'BREAKING', undefined])
        expect(changeTone({ classification }, section) === 'del', `${classification} in ${section}`).toBe(classification === 'BREAKING');
  });
  it('a contract key reads in words, with no raw path segment', () => {
    for (const [p, want] of [['service.version', 'version'], ['schema.properties.backupBucket', 'field backup bucket'], ['pactoVersion', 'contract format'], ['core.properties.retention.properties.days', 'field retention.days']])
      expect(pathWords(p)).toBe(want);
    for (const p of ['service.summary', 'schema.properties.class', 'service.lifecycle.deprecated']) expect(pathWords(p)).not.toMatch(/\bproperties\b|^service\./);
  });
});
