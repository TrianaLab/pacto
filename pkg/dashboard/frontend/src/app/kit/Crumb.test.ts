// R14-27 (RC52): one parser and href builder per route, read by every crumb. A crumb keeps the query its page was left
// with, never links to the page already shown, and the not-found page's way back is the section its trail starts at.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Crumb from './Crumb.svelte';
import NotFound from './NotFound.svelte';
import { noteVisit, keptHref, selfHref, AREAS, route, hrefFor } from '../router.ts';
import { nav } from '../ui.svelte.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const go = (h: string) => { history.replaceState(null, '', h); nav.hash = h; };

it('keeps the filter the page was left with, and never links the page already shown', () => {
  go('#/offerings?cat=data'); noteVisit('#/offerings?cat=data&drill=x');
  go('#/offerings/postgres');
  app = mount(Crumb, { target: document.body, props: { parts: [['Offerings', '#/offerings'], ['postgres']] } });
  flushSync();
  expect(document.querySelector('nav.crumb a')?.getAttribute('href')).toBe('#/offerings?cat=data');
  unmount(app);
  go('#/offerings?cat=data');
  app = mount(Crumb, { target: document.body, props: { parts: [['Offerings', '#/offerings?cat=data'], ['postgres', '#/offerings?cat=data']] } });
  flushSync();
  expect([...document.querySelectorAll('nav.crumb a')].map((a) => a.textContent)).not.toContain('postgres');
});

it('every registered route: the kept query round-trips, and a page is never its own crumb', () => {
  for (const k of Object.keys(AREAS)) {
    const path = '/' + k.replaceAll('*', 'x').split('/')[0];
    const h = hrefFor(path as `/${string}`, {});
    noteVisit(h + '?show=all');
    expect(keptHref(h, '#/elsewhere')).toBe(h + '?show=all');
    expect(keptHref(h, h), k).toBe(h);
    expect(selfHref(h + '?b=1&a=2', h + '?a=2&b=1&drill=z'), k).toBe(true);
    const r = route(h);
    if (r.kind === 'area') expect(r.route.path, k).toBe(path);
  }
});

// #706 4.1, D13: Data sources sit under Build (The platform), as the sidebar marks them
it('a not-found object under Data sources goes back to Build, never Home', () => {
  go('#/clusters/nope');
  app = mount(NotFound, { target: document.body, props: { kind: 'Cluster', name: 'nope' } });
  flushSync();
  const back = [...document.querySelectorAll('[data-notfound] a')].find((a) => /^Back to/.test(a.textContent ?? ''));
  expect(back?.textContent).toBe('Back to Build');
});
