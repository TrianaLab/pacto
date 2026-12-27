// The unit run's served To do for a test about what the reads say, not about which rows the server keeps: the rows of a
// server that keeps every item the reads dress (RC02: the served rows are the model's only source). It writes no server row
// format of its own: each row is the one todoKeyOfRow reads back to the key of an item the model dresses (dressingsOf), and
// a key no row can name fails here. The row formats themselves are held to the real server's rows by
// attention.fixture.test.ts and attention.decide.fixture.test.ts; a test of what the server leaves out sets served itself.
import { dressingsOf, type AttInput, type Group } from './app/data/attention.svelte.ts';
import { todoKeyOfRow } from './app/data/factRows.ts';
import { asRows } from './app/data/facts.testkit.ts';

export type AttRead = Omit<AttInput, 'served'> & Partial<Pick<AttInput, 'served'>>;
// rowOf: the row todoKeyOfRow names key by
const rowOf = (g: Group, key: string) => {
  const prefix = g === 'fix' ? /^fix:/ : g === 'review' ? /^draft:/ : null;
  const row = prefix ? key.replace(prefix, '') : key;
  if (todoKeyOfRow(g, row as never) !== key) throw new Error(`no ${g} row names the item ${key}`);
  return row;
};
export function servedAll<T extends AttRead>(i: T): T & Pick<AttInput, 'served'> {
  if (i.served) return i as T & Pick<AttInput, 'served'>;
  const by: Record<Group, string[]> = { decide: [], fix: [], review: [] };
  for (const x of dressingsOf(i).values()) by[x.group].push(rowOf(x.group, x.key));
  return { ...i, served: { decide: asRows(...by.decide), fix: asRows(...by.fix), review: asRows(...by.review) } };
}
