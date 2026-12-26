import { describe, it, expect, vi } from 'vitest';
import { api } from '../../lib/api.ts';
import { planAs, propose, proposedSaid } from './propose.ts';

// cold test 12 B4: one draft per person and object; a proposal that joins the open one says so
describe('propose', () => {
  it('answers the open draft the changes joined and says one draft holds them', async () => {
    const ask = vi.spyOn(api, 'blockDraftAsk').mockResolvedValueOnce({ id: 'ask-1' } as never).mockResolvedValueOnce({ id: 'ask-2', joined: 'ask-1' } as never);
    try {
      expect(await propose([{ kind: 'offering', name: 'postgresql', edit: { adapter: 'x' } }])).toBe('');
      expect(await propose([{ kind: 'offering', name: 'postgresql', edit: { allowedAccounts: ['123456789012'] } }])).toBe('ask-1');
      expect(ask).toHaveBeenCalledTimes(2);
    } finally { vi.restoreAllMocks(); }
    expect(proposedSaid({ team: 'platform' })).toBe("Proposed. It waits in team platform's Review.");
    // cold test 14 B2: the draft's id is never said
    expect(proposedSaid({ team: 'platform' }, 'ask-1')).toBe("Added to your open draft: it now holds every change you proposed for it, and it waits in team platform's Review.");
  });
  // cold test 14 B1: a proposal plans as its ask stores it, on top of the open draft; a change the person publishes plans as it publishes
  it('plans a proposal as the ask stores it', async () => {
    const ask = vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ kind: 'offering' } as never);
    const plain = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering' } as never);
    try {
      await planAs({ kind: 'offering', name: 'postgresql' }, true);
      await planAs({ kind: 'offering', name: 'postgresql' }, false);
      expect([ask.mock.calls.length, plain.mock.calls.length]).toEqual([1, 1]);
    } finally { vi.restoreAllMocks(); }
  });
});
