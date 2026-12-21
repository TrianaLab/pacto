import { describe, it, expect } from 'vitest';
// U06 (RC06): what runs in an environment reads one word on the header and the ladder's box
import { runWord } from './delivery.ts';
describe('runWord', () => {
  it('reads a reported compliance, else whether the Stage verified it, never verified for nothing reported as compliant', () => {
    expect(runWord({ comp: 'NonCompliant', verified: true })).toBe('not compliant');
    expect(runWord({ comp: 'Unknown', verified: true })).toBe('verified by its Stage, no target reports it yet');
    expect(runWord({ comp: 'Unknown', verified: false })).toBe('unknown');
  });
});
