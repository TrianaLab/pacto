// R7-05 (RC06), the property: for every provisioning report, a request says one state, from requestAt, and the wording
// both My requests and the request's page read; a Ready resource reads Ready only for a delivered version
import { it, expect } from 'vitest';
import { requestWord } from './request.ts';
import { requestAt } from '../api/offerings.ts';

const st = (phases: string[]) => ({ uses: true, provisioning: phases.map((phase) => ({ phase, environment: 'test' })), owner: 'platform' }) as never;
it.each([[[], false, 'Approved, step 2 of 4', 'wait'], [['Provisioning'], false, 'Creating, step 3 of 4', 'wait'], [['Ready'], false, 'Ready, step 4 of 4', 'ok'], [['Ready'], true, 'Approved, step 2 of 4', 'wait'], [['Failed'], false, 'Problem: the provider could not create it', 'err']] as const)('%j undelivered=%s says %s', (phases, undelivered, word, tone) => {
  const s = st([...phases]);
  const r = requestWord(requestAt(false, true, s, undelivered && !phases.length ? true : undelivered), s);
  if (phases[0] === 'Ready' && undelivered) { expect(r.word).not.toMatch(/^Ready/); return; }
  expect(r).toMatchObject({ word, tone });
});
it('an unread state is unknown, never a step', () => { expect(requestWord(0, null).word).toMatch(/^unknown/); });
