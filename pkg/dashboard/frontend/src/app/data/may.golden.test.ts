// The unit run answers person.may for a test's session by a port of pkg/facts MayOf (src/test-may.ts); this holds the
// port to the table TestPersonMayGolden writes from the Go rule, so a test never reads a permission the server would not.
import { it, expect } from 'vitest';
import golden from './testdata/person-may.json' with { type: 'json' };
import { mayOfCaller } from '../../test-may.ts';

it('the unit run\'s person.may is pkg/facts MayOf, row for row', () => {
  for (const g of golden) {
    const want = Object.fromEntries(new URLSearchParams(g.row));
    const m = mayOfCaller({ mode: g.caller.Mode, agent: g.caller.Agent, teams: g.caller.Teams ?? [], user: (g.caller as { User?: string }).User ?? '' }, g.owner, g.verb);
    expect({ allowed: String(m.allowed), ask: m.ask, who: m.who, why: m.why }, `${JSON.stringify(g.caller)} ${g.owner}|${g.verb}`).toEqual(want);
  }
  expect(golden.length).toBeGreaterThan(300);
});
