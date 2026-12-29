// From blocks you combined (composable blocks Phase 11): what a person sees before and after selecting blocks to combine.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Combined from './Combined.svelte';
import { keepCombined } from './canvas.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; sessionStorage.clear(); vi.restoreAllMocks(); forget(); });
const settle = async () => { for (let i = 0; i < 6; i++) { flushSync(); await tick(); await new Promise((f) => setTimeout(f, 0)); } flushSync(); };
const COMBINE = { from: 'shop', name: 'shop-blocks', owner: 'payments', domain: '', blocks: ['shop-db · postgresql', 'shop-store · bucket'],
  edit: { add_configuration_refs: [{ name: 'shop-db', ref: 'postgresql', values: { size: 'm', backupBucket: 'shop-store' } }, { name: 'shop-store', ref: 'bucket' }] } };

it('says how to select blocks and opens the builder when nothing was combined yet', async () => {
  app = mount(Combined, { target: document.body });
  await settle();
  const empty = document.querySelector('[data-cmb-empty]')!;
  expect(empty.textContent).toContain('Shift-click two or more of the blocks it uses');
  expect(empty.querySelector('[data-cmb-open]')!.getAttribute('href')).toBe('#/build/service?combine=1&from=catalog');
  expect(document.body.textContent).not.toMatch(/\b(composite|slot|part)\b/i);
});

it('lists the blocks combined, the defaults and what teams fill, and asks what it becomes', async () => {
  keepCombined(COMBINE);
  app = mount(Combined, { target: document.body });
  await settle();
  expect(document.querySelector('[data-cmb-from="shop"] h2')!.textContent).toBe('From blocks you combined');
  expect(document.querySelector('[data-cmb-blocks]')!.textContent).toBe('From shop: shop-db · postgresql and shop-store · bucket.');
  expect(document.querySelector('[data-cmb-defaults]')!.textContent).toContain('The values you set');
  expect(document.querySelector('[data-cmb-open]')!.textContent).toContain('The fields you left open');
  expect(document.querySelector<HTMLInputElement>('[data-cmb="name"]')!.value).toBe('shop-blocks');
  expect(document.querySelector<HTMLInputElement>('[data-cmb-offer="1"]')!.checked).toBe(true);
});

// review-from-plan (root review 18, item 3): the combine is one change, and its Review states the plan's own sentences
// (plan.says), what uses what included, and nothing the page writes itself
it('plans the combine as one change and its Review states the plan\'s sentences alone', async () => {
  vi.spyOn(api, 'fieldCheck').mockResolvedValue({ refusals: [] } as never);
  const says = ['Create shop-blocks, owned by payments, a service that runs no workload', 'Add shop-db, a postgresql, with the values it sets', 'Add shop-store, a bucket', 'shop-db uses shop-store', 'Offer shop-blocks to teams: a new service starts from it as a golden path'];
  let answer!: (v: unknown) => void;
  const plan = vi.spyOn(api, 'blockPlan').mockImplementation(() => new Promise((f) => { answer = f; }) as never);
  keepCombined(COMBINE);
  app = mount(Combined, { target: document.body });
  await settle(); await checksIdle(); await settle(); // the field checks answer after CHECK_MS
  document.querySelector<HTMLButtonElement>('[data-cf-review]')!.click();
  await settle();
  // until the plan answers, the Review shows the shared planning state and no sentence the page wrote
  expect(document.querySelector('.cf-sents [data-cf-checking]')).not.toBeNull();
  expect(document.querySelectorAll('.cf-sents [data-cf-obj]')).toHaveLength(0);
  answer({ kind: 'service', name: 'shop-blocks', intentDigest: 'sha256:i', says });
  await settle(); await settle();
  expect(plan).toHaveBeenCalledTimes(1);
  const body = plan.mock.calls[0][0] as { start?: unknown; edit?: Record<string, unknown> };
  expect(body).toMatchObject({ kind: 'service', name: 'shop-blocks', owner: 'payments', start: { scratch: {} } });
  expect(body.edit).toMatchObject({ add_configuration_refs: COMBINE.edit.add_configuration_refs, template: {} });
  expect([...document.querySelectorAll('.cf-sents [data-cf-obj] span')].map((x) => x.textContent)).toEqual(says);
});
