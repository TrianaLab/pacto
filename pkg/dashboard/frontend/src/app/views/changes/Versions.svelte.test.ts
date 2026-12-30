// R16 (the behavioural detector's rule 2, a figure equals its rows): a versions list draws each version as its own row. An
// offering's version opens the offering's History, one address for all of them, so seven rows all linking there read as
// one row under "7 versions"; a row links only to its own version, and the offering's History is linked once.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount } from 'svelte';
import Versions from './Versions.svelte';
import { serveFacts, settle } from '../../data/facts.testkit.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const rows = ['17.2.0\trunning\tprod\tk3', '17.1.0\tolder\t\tk2', '16.4.0\tolder\t\tk1'];

for (const props of [{ of: 'postgresql-provider', offering: 'postgresql' }, { of: 'orders' }]) {
  it(`every row links to its own version or nowhere (${props.offering ? 'an offering' : 'a service'})`, async () => {
    serveFacts({ 'service.versionStates': { total: rows.length, known: true, rows, unit: 'version' } });
    app = mount(Versions, { target: document.body, props });
    await settle();
    const lis = [...document.querySelectorAll('li[data-v]')];
    expect(lis.length).toBe(3);
    const hrefs = lis.flatMap((li) => [...li.querySelectorAll('a[href]')].map((a) => a.getAttribute('href')));
    expect(new Set(hrefs).size, `row links ${hrefs.join(' ')}`).toBe(hrefs.length);
    if (props.offering) expect([...document.querySelectorAll('a[href]')].filter((a) => a.getAttribute('href') === '#/offerings/postgresql?tab=history').length, 'the History, linked once').toBe(1);
  });
}

// B7 at scale: 2,000 versions with long names draw one page of the one list, never all of them
it('a service with 2,000 versions draws one page of its one list', async () => {
  const long = (i: number) => `${2000 - i}.0.0-${'x'.repeat(180)}`;
  const many = Array.from({ length: 2000 }, (_, i) => `${long(i)}\t${i === 0 ? 'next' : i === 1 ? 'running' : 'older'}\t${i === 1 ? 'prod' : ''}\tk${i}`);
  serveFacts({ 'service.versionStates': { total: many.length, known: true, rows: many.slice(0, 8), unit: 'version' } });
  app = mount(Versions, { target: document.body, props: { of: 'orders', more: '#/services/orders/contract' } });
  await settle();
  expect(document.querySelectorAll('li[data-v]').length).toBe(8);
  expect(document.querySelector('a[href="#/services/orders/contract"]')?.textContent).toBe('See the history');
});
