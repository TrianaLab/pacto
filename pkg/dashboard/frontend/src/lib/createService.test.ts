import { describe, it, expect } from 'vitest';
import { createFieldError, templateVariables } from './createService.ts';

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

describe('templateVariables', () => {
  it('reads name=value lines, typed where they read as JSON', () => {
    expect(templateVariables('replicas=9\n\n region = eu \nhttp2=true')).toEqual({ values: { replicas: 9, region: 'eu', http2: true } });
    expect(templateVariables('  ')).toEqual({});
    expect(templateVariables('=3').error).toMatch(/name=value/);
  });
});
