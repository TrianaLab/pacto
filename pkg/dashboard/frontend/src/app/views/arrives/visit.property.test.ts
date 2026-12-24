// R11-07 (RC46): a draft exists only once something is entered. Every create flow step's address (every goal of CF_GOALS,
// every step) is opened with nothing typed and must write no draft to the one draft store; one input then writes it, with
// its full key (object, source, base revision). The source walk fails a page that writes a draft from an $effect other
// than through draftStore.autosave, so a new wizard cannot write on visit.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
vi.mock('../../../lib/api.ts', () => ({ api: new Proxy({}, { get: () => () => new Promise(() => {}) }) }));
const { default: CfView } = await import('./CfView.svelte');
const { CF_GOALS } = await import('../../data/api/arrives.ts');
const drafts = await import('../../data/draftStore.ts');

const settle = async () => { for (let i = 0; i < 6; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; localStorage.clear(); });
const draftKeys = () => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:'));

describe('visiting a create flow writes no draft (R11-07)', () => {
  for (const g of CF_GOALS) for (const step of [1, 2, 3, 4])
    it(`${g[0]} step ${step}: no draft until the first input`, async () => {
      location.hash = `#/build/new?goal=${g[0]}&step=${step}`;
      app = mount(CfView, { target: document.body, props: { goal: g, step } });
      await settle();
      expect(draftKeys(), 'the visit wrote a draft').toEqual([]);
      expect(drafts.all()).toEqual([]);
      const name = document.querySelector<HTMLInputElement>('[data-cff="name"], input[type="text"]');
      if (!name) return;
      name.value = 'typed-by-me'; name.dispatchEvent(new Event('input', { bubbles: true })); await settle();
      const r = drafts.all();
      expect(r.length, 'the first input starts the draft').toBe(1);
      expect(r[0].target.kind && typeof r[0].rev === 'string' && 'source' in r[0], 'the draft carries object, revision and source').toBe(true);
    });
});

it('R11-07 class: a draft is written from an $effect only through draftStore.autosave', () => {
  const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.svelte$/.test(f) ? [p] : []; });
  const bad = walk(join(__dirname, '..', '..')).flatMap((f) => readFileSync(f, 'utf8').split('\n').filter((l) => /\$effect(\.pre)?\(/.test(l) && /\b(drafts|store)\.(save|replace)\(|\bedSave\((?!null)/.test(l)).map((l) => `${f}: ${l.trim().slice(0, 120)}`));
  expect(bad).toEqual([]);
});
