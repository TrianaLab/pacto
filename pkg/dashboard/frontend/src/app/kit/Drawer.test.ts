// One drawer (frontend-15): the backdrop closes through the Frame's data-close, so a close writes the address once.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import Frame from '../Frame.svelte';
import Drawer from './Drawer.svelte';
import { ui } from '../ui.svelte.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; location.hash = ''; });
const body = createRawSnippet(() => ({ render: () => '<p>body</p>' }));
const drawer = () => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(Drawer, { target: d, props: { title: 'Run record', closeHref: '#/runs', children: body } })); flushSync(); return d; };

describe('kit Drawer', () => {
  it('leaves the close to the Frame: the backdrop alone writes nothing', () => {
    location.hash = '#/runs?run=1';
    const d = drawer();
    d.querySelector<HTMLElement>('.drawer-bg')!.click();
    expect(location.hash).toBe('#/runs?run=1');
    expect(d.querySelector('footer')).toBeNull();
  });
  it('closes once through the Frame', () => {
    location.hash = '#/runs?run=1';
    const f = document.createElement('div'); document.body.append(f);
    apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
    drawer().querySelector<HTMLElement>('.drawer-bg')!.click();
    expect(location.hash).toBe('#/runs');
  });
});

// R18-49 detector: every drawer (kit Drawer and ChangeFlow's) locks the page's scroll and scrolls its own body
import { readFileSync } from 'node:fs';
it('an open drawer holds the page still and scrolls itself', () => {
  const css = readFileSync('src/app/styles/kit.css', 'utf8');
  expect(css).toMatch(/html:has\(\.drawer\)\s*\{\s*overflow:\s*hidden/);
  expect(css).toMatch(/\.drawer \.body \{[^}]*min-block-size:\s*0/);
  expect(readFileSync('src/app/kit/ChangeFlow.svelte', 'utf8')).not.toMatch(/class="more" data-cf-version/);
});
