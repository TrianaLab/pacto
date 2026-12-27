// The waffle (RC12): its squares are the rows of the served fact it is handed (golden.services of a golden path), one page
// at a time from the server, grouped by the state the page read for each; a row the page holds no model of is a square
// Pacto cannot tell, never left out, and the pager counts the fact's total.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Waffle from './Waffle.svelte';
import { serveFacts, settle } from '../data/facts.testkit.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; history.replaceState(null, '', '#/'); });
const draw = async (rows: string[], dress: [string, string][], per = 400) => {
  serveFacts({ 'golden.services|||||gp': { total: rows.length, known: true, rows, unit: 'service' } });
  app = mount(Waffle, { target: document.body, props: { k: 'golden.services', at: { object: 'gp' }, dress: new Map(dress.map(([name, state]) => [name, { name, state, items: 0 }])), label: 'services created from gp', per } });
  flushSync();
  await settle();
};
const groups = () => [...document.querySelectorAll('.wg')].map((g) => [g.querySelector('.wl')!.textContent, [...g.querySelectorAll('.sq')].map((q) => q.getAttribute('data-ent'))]);

it('draws a square for every row of the fact, grouped by state, worst first, and one it holds no model of as unknown', async () => {
  await draw(['service/a', 'service/b', 'service/c'], [['a', 'ok'], ['b', 'err']]);
  expect(groups()).toEqual([['✕Not compliant', ['svc:b']], ['?Unknown', ['svc:c']], ['✓Compliant', ['svc:a']]].map(([l, e]) => [expect.stringContaining(String(l).slice(1)), e]));
});

it('pages on the server: the page in the address is the rows of that page, the pager counts the fact', async () => {
  history.replaceState(null, '', '#/?wpage=2');
  await draw(Array.from({ length: 8 }, (_, i) => `service/s${i}`), [], 3);
  expect([...document.querySelectorAll('.sq')].map((q) => q.getAttribute('data-ent'))).toEqual(['svc:s3', 'svc:s4', 'svc:s5']);
  expect(document.querySelector('.pager')!.textContent).toContain('4–6 of 8');
});
