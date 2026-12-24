// R11-35 (RC74): the person in the top bar is kept in every state: a failed session read shows the person last read (or
// the host's signed-in person), never "Menu"; an answer replaces it and one naming nobody clears it.
import { describe, it, expect, beforeEach } from 'vitest';
import { keepUser } from './frame.svelte.ts';

describe('keepUser', () => {
  beforeEach(() => { sessionStorage.clear(); delete (window as unknown as { __pactoAs?: string }).__pactoAs; delete (window as unknown as { __pactoPeople?: unknown }).__pactoPeople; });
  it('a failed read keeps the person last read', () => {
    expect(keepUser({ signedIn: true }, { name: 'Alice', email: 'a@x' })).toEqual({ name: 'Alice', email: 'a@x' });
    expect(keepUser(null, undefined)).toEqual({ name: 'Alice', email: 'a@x' });
  });
  it('a failed first read names the host\'s person', () => {
    Object.assign(window, { __pactoAs: 'sam', __pactoPeople: [['sam', 'Sam', 'team payments', 'sam@x']] });
    expect(keepUser(null, undefined)).toEqual({ name: 'Sam', email: 'sam@x' });
  });
  it('an answer naming nobody clears it', () => {
    keepUser({ signedIn: true }, { name: 'Alice', email: 'a@x' });
    expect(keepUser({ signedIn: false }, null)).toBeNull();
    expect(keepUser(null, undefined)).toBeNull();
  });
});
