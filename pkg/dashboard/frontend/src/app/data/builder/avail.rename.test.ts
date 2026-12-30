import { it, expect } from 'vitest';
import { renameAvail } from './avail.ts';

// #706: a rename carries the environment picks to the new name; renaming back restores them, and no list keeps the old name
it('the picks follow the draft through a rename and back', () => {
  const picks = { dev: ['redis', 'rds-postgres'], prod: ['rds-postgres'], qa: ['redis'] };
  const renamed = renameAvail(picks, 'rds-postgres', 'managed-postgres');
  expect(renamed).toEqual({ dev: ['redis', 'managed-postgres'], prod: ['managed-postgres'], qa: ['redis'] });
  expect(JSON.stringify(renamed)).not.toContain('rds-postgres');
  expect(renameAvail(renamed, 'managed-postgres', 'rds-postgres')).toEqual(picks);
  expect(renameAvail(picks, '', 'x')).toBe(picks);
  expect(renameAvail(undefined, 'a', 'b')).toBeUndefined();
});
