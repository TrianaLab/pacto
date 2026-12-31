// R17-17 (RC22): a value is said in words: an identity record by its name, never its issuer URL and subject regex
import { it, expect } from 'vitest';
import { valueSaid } from './deltaWords.ts';
it('says an identity record by its name and a map by its fields in words', () => {
  const alice = { issuer: 'https://login.example/realms/x', name: 'alice', subject: '^alice@example\\.com$' };
  expect(valueSaid([alice, { ...alice, name: 'carol' }])).toBe('alice, carol');
  expect(valueSaid({ bootstrap: 'team:platform' })).not.toMatch(/[{}]/);
  expect(valueSaid(null)).toBe('none');
});
