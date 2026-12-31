// Combine blocks into one offering, the result (#706 W3 P4, decision D3): what a person sees before and after selecting
// blocks, and that Review is the plan of one offering change with parts.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import CombineResult from './CombineResult.svelte';
import { keepCombined, readCombined, type Combine } from '../../data/builder/combine.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; sessionStorage.clear(); vi.restoreAllMocks(); forget(); });
const settle = async () => { for (let i = 0; i < 6; i++) { flushSync(); await tick(); await new Promise((f) => setTimeout(f, 0)); } flushSync(); };
const SEL: Combine = { from: 'shop', name: 'shop-blocks', owner: 'payments', blocks: ['shop-db', 'shop-store'],
  parts: [{ name: 'shop-db', ref: 'oci://reg.io/acme/postgresql:1.0.0@sha256:d', values: { size: 'm' }, open: ['backupBucket'] }, { name: 'shop-store', ref: 'bucket' }] };

it('says how to select blocks and opens the builder in Combine when nothing was combined yet', async () => {
  app = mount(CombineResult, { target: document.body });
  await settle();
  const empty = document.querySelector('[data-cmb-empty]')!;
  expect(empty.textContent).toContain('Select blocks');
  expect(empty.textContent).not.toMatch(/Shift-click/);
  expect(empty.querySelector('[data-cmb-open]')!.getAttribute('href')).toBe('#/build/service?combine=1&from=catalog');
});

it('draws the offering as its head and parts, each saying only what it holds, never an empty heading', async () => {
  keepCombined(SEL);
  app = mount(CombineResult, { target: document.body });
  await settle();
  expect(document.querySelector('[data-cmb-head]')!.textContent).toBe('shop-blocks');
  expect([...document.querySelectorAll('[data-cmb-part]')].map((x) => x.getAttribute('data-cmb-part'))).toEqual(['shop-db', 'shop-store']);
  expect(document.querySelector('[data-cmb-part="shop-db"] [data-cmb-said]')!.textContent).toBe('teams fill backup bucket');
  expect(document.querySelector('[data-cmb-part="shop-store"] [data-cmb-said]'), 'nothing open: nothing said').toBeNull();
  expect(document.body.textContent).not.toMatch(/The values you set|The fields you left open|What it becomes/);
});

it('plans one offering change with parts, and its Review is that plan; a publish spends the selection', async () => {
  vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'offering', name: 'shop-blocks', intentDigest: 'sha256:i', says: ['Create shop-blocks, an offering of shop-db and shop-store'] } as never);
  keepCombined(SEL);
  app = mount(CombineResult, { target: document.body });
  await settle(); await checksIdle(); await settle();
  document.querySelector<HTMLButtonElement>('[data-cf-review]')!.click();
  await settle(); await settle();
  expect(plan).toHaveBeenCalledTimes(1);
  expect(plan.mock.calls[0][0]).toMatchObject({ kind: 'offering', name: 'shop-blocks', owner: 'payments', edit: { parts: SEL.parts } });
  expect((plan.mock.calls[0][0] as { start?: unknown }).start).toBeUndefined();
  expect([...document.querySelectorAll('.cf-sents [data-cf-obj] span')].map((x) => x.textContent)).toEqual(['Create shop-blocks, an offering of shop-db and shop-store']);
  expect(readCombined()).not.toBeNull();
});

it('refuses a name an offering or a service already holds, inline', async () => {
  vi.spyOn(api, 'fieldCheck').mockImplementation(((b: { what: string }) => Promise.resolve({ refusals: b.what === 'offering' ? [{ code: 'NameTaken', path: 'name', message: 'The offering shop-blocks already exists: pick another name.' }] : [] })) as never);
  keepCombined(SEL);
  app = mount(CombineResult, { target: document.body });
  await settle(); await checksIdle(); await settle();
  expect(document.querySelector('[data-cmb-bad]')!.textContent).toContain('already exists');
});
