// R5-18 (RC32): one lens banner. Every lens says which lens is on, what it shows and its one exit, a link Tab reaches,
// and no other component draws a lens exit (the Security card and the unowned pill were two).
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import LensBanner, { LENSES } from './LensBanner.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; });

it('every lens draws the one banner with one exit that clears the lens', () => {
  for (const lens of Object.keys(LENSES)) {
    location.hash = `#/?lens=${lens}&group=team`;
    app = mount(LensBanner, { target: document.body, props: { lens } }); flushSync();
    const exits = document.querySelectorAll<HTMLAnchorElement>('[data-lens-leave]');
    expect(exits.length, lens).toBe(1);
    expect(exits[0].textContent).toBe(`Leave the ${LENSES[lens][0]} lens`);
    const q = new URLSearchParams(exits[0].getAttribute('href')!.split('?')[1] ?? '');
    expect(q.get('lens'), lens).toBeNull();
    expect(q.get('group'), 'the grouping stays').toBe('team');
    expect(document.querySelector('#modebar')?.textContent).toContain(LENSES[lens][1]);
    unmount(app); app = null; document.body.innerHTML = '';
  }
});
it('no lens draws nothing', () => { app = mount(LensBanner, { target: document.body, props: { lens: '' } }); flushSync(); expect(document.querySelector('#modebar')).toBeNull(); });
it('only the lens banner draws a lens exit', () => {
  const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
  const bad = files(join(__dirname, '..')).filter((f) => !f.endsWith('LensBanner.svelte') && /data-lens-leave|Leave the [A-Z][a-z]+ lens/.test(readFileSync(f, 'utf8')));
  expect(bad).toEqual([]);
});

it('R14-24 (RC63): the lens sentence and its count links are one flex item beside the one exit', async () => {
  const { mount, unmount, flushSync, createRawSnippet } = await import('svelte');
  const { default: LB } = await import('./LensBanner.svelte');
  const detail = createRawSnippet(() => ({ render: () => '<span>Worst: <a href="#/x">3 services</a> and <a href="#/y">2 teams</a></span>' }));
  const app = mount(LB, { target: document.body, props: { lens: 'security', detail } });
  flushSync();
  const bar = document.querySelector('#modebar')!;
  expect([...bar.children].map((c) => c.tagName.toLowerCase())).toEqual(['span', 'a']);
  expect(bar.querySelector('[data-lens-said]')!.querySelectorAll('a').length).toBe(2);
  unmount(app);
});
