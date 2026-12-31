// A refused value's notice belongs to the address that read it (RC52): another address of the same page, reached by a
// link or through a page that draws nothing (path-graph's soft return to a seed), never draws the last address's refusal.
// It did: #/build/path?focus=env:prod showed "it names no environment called prod/gate:…" after a gate's zoom, so a
// reader read a false notice and path-graph opened a fresh document for every such return (385 in one part).
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import RenderView from './RenderView.svelte';
import Probe from './testdata/Probe.svelte';
import { route, AREAS } from './router.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; delete AREAS.metrics; document.body.innerHTML = ''; location.hash = ''; });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const notice = () => document.querySelector('[data-refused-param=focus]');

it('another address of the same page draws none of the last one\'s refusals, directly or through a page that draws nothing', async () => {
  AREAS.metrics = async () => ({ pages: [{ match: () => true, load: async () => ({ n: 1 }), view: Probe, refuse: (_p: unknown, r: { query: URLSearchParams }) => (r.query.get('focus') === 'bad' ? [['focus', 'it names nothing']] : []) as [string, string][] }] });
  const go = async (h: string) => { location.hash = h; p.res = route(h); await settle(); };
  location.hash = '#/metrics?focus=bad';
  const p = $state({ res: route('#/metrics?focus=bad') });
  app = mount(RenderView, { target: document.body, props: p });
  await settle();
  expect(notice(), 'the refused address says it').not.toBeNull();
  await go('#/metrics?focus=good');
  expect(notice(), 'a link to another address').toBeNull();
  await go('#/metrics?focus=bad');
  expect(notice()).not.toBeNull();
  await go('#/nowhere');
  await go('#/metrics?focus=good');
  expect(notice(), 'a return through a page that draws nothing').toBeNull();
  await go('#/metrics?focus=bad');
  expect(notice(), 'the refused address says it again').not.toBeNull();
});
