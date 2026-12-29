import { describe, it, expect } from 'vitest';
import { conflictsAt, looseConflicts } from './stageOps.ts';

// R15-fields: a refused delivery plan's conflicts and failed gates are the server's refusals (pkg/delivery PlanRefusals):
// the dialog shows each code and message as served, at the field of the parameter its path names
describe('the day-2 dialog reads the served refusals', () => {
  const plan = {
    conflicts: ['PointerMoved: from is "a" but the Stage runs "b"', 'replicas must be between 0 and 10, not 15'],
    refusals: [{ code: 'PointerMoved', path: '', message: 'from is "a" but the Stage runs "b"' }, { code: 'ArgumentInvalid', path: 'replicas', message: 'Replicas must be between 0 and 10, not 15.' }],
  };
  it('puts each served refusal at its parameter\'s field, code and words unchanged', () => {
    expect(conflictsAt(plan)).toEqual([{ code: 'PointerMoved', path: '', message: 'from is "a" but the Stage runs "b"' }, { code: 'ArgumentInvalid', path: 'replicas', message: 'Replicas must be between 0 and 10, not 15.' }]);
    expect(conflictsAt({})).toEqual([]);
  });
  it('says in the callout only the conflicts no field shows, the served sentence matched by its words', () => {
    expect(looseConflicts(plan)).toEqual(['PointerMoved: from is "a" but the Stage runs "b"']);
    expect(looseConflicts({ conflicts: ['StageFrozen: weekend'] })).toEqual(['StageFrozen: weekend']);
  });
});
