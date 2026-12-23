import { describe, it, expect } from 'vitest';
// U06 (RC06): what runs in an environment reads one word on the header and the ladder's box
import { runWord } from './delivery.ts';
describe('runWord', () => {
  it('reads a reported compliance, else whether the Stage verified it, never verified for nothing reported as compliant', () => {
    expect(runWord({ comp: 'NonCompliant', verified: true })).toBe('not compliant');
    expect(runWord({ comp: 'Unknown', verified: true })).toBe('verified by its Stage');
    expect(runWord({ comp: 'Unknown', verified: false })).toBe('unknown');
  });
});

// round 3 W10/W14 (RC33, RC10): a hold's reason reads as a sentence on every surface, never a record name
import { holdWhy } from './delivery.ts';
import { it as itH, expect as exH } from 'vitest';
itH('W10: holdWhy reads the promoter\'s reason as words', () => {
  exH(holdWhy('payments-freeze-41: frozen: ')).toBe('frozen by Freeze of payments, no reason given');
  exH(holdWhy('payments-freeze-41: frozen: batch window')).toBe('frozen by Freeze of payments: batch window');
  // R6-05 (RC10): a freeze names the person who asked for it, never the operation, as its actor
  exH(holdWhy('payments-freeze-41: frozen by alice@example.com: batch window')).toBe('frozen by alice@example.com: batch window');
  exH(holdWhy('pay-agent-pause-3: maintenance', 'paused')).toBe('paused by Freeze of pay-agent: maintenance');
  exH(holdWhy('frozen by alice@example.com while the batch runs')).toBe('frozen by alice@example.com while the batch runs');
  exH(holdWhy('')).toBe('frozen, no reason given');
});
