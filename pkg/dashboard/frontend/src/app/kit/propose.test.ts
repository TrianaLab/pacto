import { describe, it, expect, vi } from 'vitest';
import { api } from '../../lib/api.ts';
import { propose, proposedSaid } from './propose.ts';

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
    expect(proposedSaid({ team: 'platform' }, 'ask-1')).toBe("Added to your open draft ask-1: one draft now holds every change you proposed for it, and it waits in team platform's Review.");
  });
});
