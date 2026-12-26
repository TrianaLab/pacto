// RC38: the dashboard's one team normaliser (teamKey) reads every team the way the server's (pkg/contract TeamName)
// does, over the one table both are held to (pkg/contract/testdata/team-names.json, TestTeamNameCases).
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { teamKey } from './identity.ts';

const { cases } = JSON.parse(readFileSync(join(__dirname, '../../../../../../contract/testdata/team-names.json'), 'utf8')) as { cases: [string, string][] };

it('teamKey is contract.TeamName on every case', () => {
  expect(cases.length).toBeGreaterThan(5);
  for (const [in_, want] of cases) expect(teamKey(in_), in_).toBe(want);
});
