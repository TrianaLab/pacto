// R8-36: a team's contact links never read "Docs Docs": one link per address, and two of one kind name their host
import { it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ContactLinks from './ContactLinks.svelte';
import { contactLink } from './kit.ts';

it('tells two links of one kind apart and drops a repeated address', () => {
  const links = [{ type: 'docs', value: 'https://docs.example.com/pay' }, { type: 'wiki', value: 'https://wiki.example.com/pay' }, { type: 'url', value: 'https://docs.example.com/pay' }].map(contactLink);
  const app = mount(ContactLinks, { target: document.body, props: { links } }); flushSync();
  expect([...document.querySelectorAll('a')].map((a) => a.textContent)).toEqual(['Docs (docs.example.com)', 'Docs (wiki.example.com)']);
  unmount(app); document.body.innerHTML = '';
});
