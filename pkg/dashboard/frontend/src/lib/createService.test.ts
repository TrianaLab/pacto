import { describe, it, expect } from 'vitest';
import { createFieldError } from './createService.ts';

describe('createFieldError', () => {
  it('names the first wrong essential field', () => {
    expect(createFieldError('', '', '').field).toBe('name');
    expect(createFieldError('Bad_Name', '', 'ns').field).toBe('name');
    expect(createFieldError('ok', 'bad team!', 'ns').field).toBe('owner');
    expect(createFieldError('ok', '', '').field).toBe('namespace');
    expect(createFieldError('ok', 'billing', 'Team_B').field).toBe('namespace');
    expect(createFieldError('ok', 'billing', 'team-b')).toEqual({ field: '', message: '' });
  });
});

