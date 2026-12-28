// R17 (rule 6): a fact said in words is noted for the address it was said on. The behavioural detector reads the notes
// (__pactoFactsSaid) and holds the words it finds on the page to them; a note said on ?show=payments ("Show all 15 things you
// can fix" over team:payments) read again on ?show=all, where the same words are said over everything, drew a team figure on
// a page that shows every team.
import { describe, it, expect } from 'vitest';
import { factSaid, type Fact } from './fact.svelte.ts';

const known = (scope: Record<string, string>): Fact => ({ key: 'todo.fix', state: 'known', total: 15, rows: [], unit: 'thing', scope, asOf: '' }) as unknown as Fact;
const said = () => (globalThis as { __pactoFactsSaid?: () => { scope: unknown; on: string }[] }).__pactoFactsSaid!();

describe('factSaid notes (rule 6)', () => {
  it('reads only the notes said on the address the page is on', () => {
    location.hash = '#/?show=payments';
    factSaid(known({ team: 'team:payments' }));
    location.hash = '#/?show=all';
    expect(said().map((x) => x.scope)).toEqual([]);
    factSaid(known({}));
    expect(said().map((x) => x.scope)).toEqual([{}]);
  });
});
