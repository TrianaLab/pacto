// A new page, and the same page in a new mode (the service page's edit mode, a tab), start at the top; the same page under
// a new filter keeps the reader's place (cold test 3 C1: Change and Done landed mid-page).
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import RenderView from './RenderView.svelte';
import Probe from './testdata/Probe.svelte';
import { route, AREAS } from './router.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; delete AREAS.services; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };

it('starts at the top when the page enters or leaves its edit mode, and keeps the place under a filter', async () => {
  AREAS.services = async () => ({ pages: [{ match: () => true, load: async () => ({ n: 1 }), view: Probe }] });
  const p = $state({ res: route('#/services/a') });
  app = mount(RenderView, { target: document.body, props: p });
  await settle();
  const to = vi.spyOn(window, 'scrollTo').mockImplementation(() => {});
  p.res = route('#/services/a?edit=1');
  await settle();
  expect(to, 'entering edit mode').toHaveBeenCalledWith(0, 0);
  to.mockClear();
  p.res = route('#/services/a');
  await settle();
  expect(to, 'Done').toHaveBeenCalledWith(0, 0);
  to.mockClear();
  p.res = route('#/services/a?tgf=Unknown');
  await settle();
  expect(to, 'a filter keeps the place').not.toHaveBeenCalled();
});
