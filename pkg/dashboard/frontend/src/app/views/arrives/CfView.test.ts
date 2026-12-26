// The create flow's summary sheet (cfView, #600 M10b): on a phone it is a modal dialog while open, and a dialog is where
// Ask an agent draws (flow audit C4); while it is a plain rail beside the steps the page header's Ask an agent is the
// page's one, so the rail draws no agent row and no sentence about a button it lacks
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
vi.mock('../../../lib/api.ts', () => ({ api: new Proxy({}, { get: () => () => new Promise(() => {}) }) }));
const { default: CfView } = await import('./CfView.svelte');
const { CF_GOALS } = await import('../../data/api/arrives.ts');

const settle = async () => { for (let i = 0; i < 6; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; sessionStorage.clear(); });

describe('the create flow summary sheet', () => {
  for (const g of ['golden-path', 'offer'])
    it(`${g}: draws Ask an agent while the sheet is open, and nothing about it while it is a rail`, async () => {
      location.hash = `#/build/new?goal=${g}&step=2`;
      app = mount(CfView, { target: document.body, props: { goal: CF_GOALS.find((x) => x[0] === g)!, step: 2 } });
      await settle();
      const rail = document.querySelector('#cf-rail')!;
      expect(rail.querySelector('.cf-rail-a'), 'no agent row in the rail').toBeNull();
      document.querySelector<HTMLButtonElement>('[data-cfsheet="1"]')!.click();
      await settle();
      expect(rail.getAttribute('role')).toBe('dialog');
      expect(rail.querySelector('.cf-rail-a button.apb')?.getAttribute('aria-label')).toBe('Ask an agent');
      rail.querySelector<HTMLButtonElement>('[data-cfsheet="0"]')!.click();
      await settle();
      expect(rail.querySelector('.cf-rail-a')).toBeNull();
    });
});

// Go to it and Fix it focus the field an error names (data-cff): every field the create flows' checks name has one, so the
// click always lands (path-graph part 114: "Go to it" for a missing pick did nothing, no field was named pick)
it('every field a create-flow error names is on the page as data-cff', async () => {
  const { readFileSync } = await import('node:fs');
  const at = (f: string) => readFileSync(new URL(f, import.meta.url), 'utf8');
  const named = new Set([...at('../../data/api/arrives.ts').matchAll(/\bf: '([a-zA-Z]+)'/g)].map((m) => m[1]));
  const page = at('./CfView.svelte') + at('./CfOther.svelte');
  const missing = [...named].filter((f) => !page.includes(`data-cff="${f}"`) && !page.includes(`'data-cff': '${f}'`));
  expect(missing).toEqual([]);
});

// R7-22 (RC67), the property over every wizard and every start it offers: step 2 lists the choices the source's input
// schema asks, or says why there are none (unknown, not none, when Pacto did not read them), never a bare "Nothing to
// choose here"; and step 4 says what a new service started from a golden path gets
it.each(['golden-path', 'offer'])('R7-22: %s step 2 never says a bare Nothing to choose', async (g) => {
  const { save } = await import('../../data/draftStore.ts');
  const { cfNew, cfStarters } = await import('../../data/api/arrives.ts');
  for (const pick of cfStarters(g).slice(0, 2)) {
    save('wizard', g, { ...cfNew(g), name: 'x', pick: { ...pick, params: [] } }, { base: { rev: '' }, source: '' });
    location.hash = `#/build/new?goal=${g}&step=2`;
    app = mount(CfView, { target: document.body, props: { goal: CF_GOALS.find((x) => x[0] === g)!, step: 2 } });
    await settle();
    const t = document.body.textContent ?? '';
    expect(t).not.toMatch(/Nothing to choose here/);
    expect(document.querySelector('[data-cf-choices], .cf-skip, [data-cf-choices-unknown]'), pick.id).not.toBeNull();
    unmount(app); app = undefined; document.body.innerHTML = '';
  }
  const src = (await import('node:fs')).readFileSync((await import('node:path')).join(__dirname, 'CfView.svelte'), 'utf8');
  // R10-22 (RC67): the review says the new service gets its own first version, never the template's name as its version
  expect(src).toMatch(/A new service started from it is built from the template/);
  expect(src).not.toMatch(/as its first version/);
});
