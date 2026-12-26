// cold test 13 C10: every count on Home says what it counts
import { describe, it, expect } from 'vitest';
import { captionText } from './render';

describe('captionText', () => {
  it('names the services a group counts, and leaves the external group to its own name', () => {
    expect(captionText({ label: 'payments', kind: 'domain' } as never, 30)).toBe('payments · 30 services');
    expect(captionText({ label: 'No domain', kind: 'domain' } as never, 1)).toBe('No domain · 1 service');
    expect(captionText({ label: 'External systems', kind: 'external' } as never, 1)).toBe('External systems · 1');
  });
});
