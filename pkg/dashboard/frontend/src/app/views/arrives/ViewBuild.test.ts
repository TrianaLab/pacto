// Sidebar Build opens the Build hub, before and after the first publish of the platform map (cold test 3, C13).
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewBuild from './ViewBuild.svelte';
import { route as parse, type Route } from '../../router.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('stays on the hub once the platform map is published', async () => {
  location.hash = '#/build';
  const r = parse('#/build');
  if (r.kind !== 'area') throw new Error('no area');
  const map = { doc: { x: 1 }, rungs: [], ladders: [] };
  app = mount(ViewBuild, { target: document.body, props: { route: r.route as Route, map: map as never } });
  flushSync(); await tick(); await new Promise((f) => setTimeout(f, 0));
  expect(location.hash).toBe('#/build');
  expect(document.querySelector('h1')?.textContent).toBe('Build');
});
