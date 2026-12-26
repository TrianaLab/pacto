// R12-04 (RC10): a change's consumers are ONE set, the consumers it declares joined with the fleet's observed callers, so
// the decision page, its Approve and Reject dialogs and the board never say "Consumers: payments-router" beside 6 callers.
import { describe, it, expect } from 'vitest';
import { joinConsumers, consumerWords } from './delivery.ts';

describe('one consumer set (R12-04)', () => {
  it('joins declared consumers with observed callers, each once', () => {
    const c = joinConsumers(['payments-router'], { names: ['payments-router', 'checkout', 'ledger'], said: '3 callers' });
    expect(c).toEqual({ names: ['payments-router', 'checkout', 'ledger'], said: '3 callers' });
    expect(consumerWords(false, c).fact).toBe('payments-router, checkout, ledger');
  });
  it('drops the callers\' count words once a declared consumer adds a name they do not hold', () => {
    expect(joinConsumers(['router'], { names: ['a'], said: '1 caller' })).toEqual({ names: ['router', 'a'], said: '' });
  });
  it('is unknown only when neither side is known, and none when both are empty', () => {
    expect(joinConsumers(null, null)).toBeNull();
    expect(joinConsumers([], { names: [], said: '' })).toEqual({ names: [], said: '' });
    expect(joinConsumers(['a'], null)).toEqual({ names: ['a'], said: '' });
  });
});
