// R14-11 (RC98), property over every registered route: a page that throws while it draws shows the one human error state
// (never the framework's message), and navigating anywhere else, the same page under another step or goal included,
// clears it. A route added to AREAS is covered without a new line here.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import RenderView from './RenderView.svelte';
import Thrower from './testdata/Thrower.svelte';
import { route, AREAS } from './router.ts';
import { RENDER_TEXT } from './kit/chunkLoad.ts';

vi.mock('./data/urlParams.ts', async (orig) => ({ ...(await orig<typeof import('./data/urlParams.ts')>()), missingNamed: async () => null }));
const KEYS = Object.keys(AREAS);
const REAL = { ...AREAS };
let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; Object.assign(AREAS, REAL); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); } flushSync(); };
// a page of the area that throws while the address carries boom (the shell's ?show= key, which every page keeps)
const area = async () => ({ pages: [{ match: () => true, load: async (r: { query: URLSearchParams }) => ({ n: r.query.get('show') === 'boom' ? 'boom' : 'ok' }), view: Thrower }] });
const pathOf = (k: string) => '#/' + (k ? k.replaceAll('*', 'sample') + (k.includes('/') ? '' : '/sample') : '');

it('has routes to walk', () => expect(KEYS.length).toBeGreaterThan(10));

for (const k of KEYS) {
  it(`route "${k || 'Home'}": a render error is human and clears on navigation`, async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    for (const x of KEYS) AREAS[x] = area;
    const base = pathOf(k), r0 = route(base + '?show=boom');
    expect(r0.kind, base).toBe('area');
    const p = $state({ res: r0 });
    app = mount(RenderView, { target: document.body, props: p });
    await vi.waitFor(() => expect(document.querySelector('[data-render-error]'), base).not.toBeNull());
    const t = document.querySelector('[data-render-error]')!.textContent!;
    expect(t).toContain(RENDER_TEXT);
    expect(t).not.toMatch(/svelte\.dev|each_key/i);
    expect(document.querySelectorAll('[data-render-error] [data-load-error-act]').length).toBe(1);
    // the same page under another query (the next step of a wizard) draws afresh
    p.res = route(base);
    await settle();
    await vi.waitFor(() => expect(document.querySelector('h1.probe')?.textContent).toBe('ok'));
    expect(document.querySelector('[data-render-error]')).toBeNull();
    // fail again, then leave for another route: nothing carries
    p.res = route(base + '?show=boom');
    await vi.waitFor(() => expect(document.querySelector('[data-render-error]')).not.toBeNull());
    p.res = route(k === 'metrics' ? '#/audit' : '#/metrics');
    await vi.waitFor(() => expect(document.querySelector('h1.probe')?.textContent).toBe('ok'));
    expect(document.querySelector('[data-render-error]')).toBeNull();
  });
}
