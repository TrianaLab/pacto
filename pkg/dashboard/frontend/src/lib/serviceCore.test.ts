import { describe, it, expect } from 'vitest';
import { ownerContact } from './serviceCore.ts';

describe('ownerContact', () => {
  it('prefers a contact a person can follow over the first one listed', () => {
    expect(ownerContact([{ type: 'chat', value: '#payments' }, { type: 'email', value: 'team@acme.com' }]))
      .toEqual({ href: 'mailto:team@acme.com', label: 'Message owner', value: 'team@acme.com' });
    expect(ownerContact([{ type: 'chat', value: '#payments' }, { value: 'https://acme.com/team' }])?.href).toBe('https://acme.com/team');
  });
  it('keeps a contact with no link as plain text, and nothing as nothing', () => {
    expect(ownerContact([{ type: 'chat', value: '#payments' }])).toEqual({ href: '', label: 'Owner contact', value: '#payments' });
    expect(ownerContact([{ type: 'email' }])).toBeNull();
    expect(ownerContact(null)).toBeNull();
  });
});
