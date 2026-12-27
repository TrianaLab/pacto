// cold test 5 M9 and C1: while search waits for its data it says it is searching, never No match; a no-match names only
// real things to try, never an unrelated command such as approve
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Palette from './Palette.svelte';
import { palette } from './ui.svelte.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; palette.pending = false; palette.items = []; palette.examples = {}; });

const type = (q: string) => { const i = document.querySelector<HTMLInputElement>('#sq')!; i.value = q; i.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };

it('says it is searching while the search waits, then No match without an unrelated command', () => {
  palette.query = () => {}; palette.items = []; palette.examples = { service: 'orders' };
  app = mount(Palette, { target: document.body }); flushSync();
  palette.pending = true; type('restore zzz');
  expect(document.querySelector('[data-sp-busy]')?.textContent).toBe('Loading services and teams…');
  palette.pending = false; flushSync();
  const e = document.querySelector('.sp-empty')!.textContent!;
  expect(e).toContain('No match for “restore zzz”');
  expect(e).toContain('a service such as orders');
  expect(e).not.toContain('approve');
});

// U16: a no-match always offers a way forward
// RC33: never the Audit log's free-text search, which matched every event naming the words; a question about who did
// what is the palette's exact Audit log answer (palette.ts auditAnswer)
it('a no-match offers the settings and the Glossary for what was typed', () => {
  palette.query = () => {}; palette.items = []; palette.examples = {};
  app = mount(Palette, { target: document.body }); flushSync();
  type('zzz qq');
  const f = document.querySelector('[data-sp-forward]')!;
  expect([...f.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['#/settings?q=zzz%20qq', '#/?glossary=zzz%20qq']);
});
