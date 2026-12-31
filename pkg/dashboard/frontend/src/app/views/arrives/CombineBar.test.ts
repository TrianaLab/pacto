// Combine mode's banner (#706 W3 P4): Select blocks ticks blocks by checkbox, Combine N blocks counts only the blocks
// still drawn, and the list holds thousands of blocks with 200-character names.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import CombineBar from './CombineBar.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('says the mode, ticks blocks by checkbox and combines two or more', () => {
  const onCombine = vi.fn(), onCancel = vi.fn();
  const props = ({ blocks: [{ id: 'a', name: 'shop-db', offering: 'postgresql' }, { id: 'b', name: 'shop-store', offering: 'bucket' }], sel: ['gone'] as string[], picking: false, onCombine, onCancel });
  app = mount(CombineBar, { target: document.body, props });
  expect(document.querySelector('[data-cb-combine-banner]')!.textContent).toBe('Combine: select the blocks to make one offering');
  const go = document.querySelector<HTMLButtonElement>('[data-cb-combine]')!;
  expect(go.textContent).toBe('Combine 0 blocks');
  expect(go.disabled).toBe(true);
  document.querySelector<HTMLButtonElement>('[data-cb-select]')!.click(); flushSync();
  for (const n of ['shop-db', 'shop-store']) { document.querySelector<HTMLInputElement>(`[data-cb-pick="${n}"]`)!.click(); flushSync(); }
  expect(go.textContent).toBe('Combine 2 blocks');
  go.click();
  expect(onCombine).toHaveBeenCalledTimes(1);
  document.querySelector<HTMLButtonElement>('[data-cb-combine-cancel]')!.click();
  expect(onCancel).toHaveBeenCalledTimes(1);
});

it('lists 2,000 blocks with 200-character names, each one checkbox in one scrolling list', () => {
  const blocks = Array.from({ length: 2000 }, (_, i) => ({ id: `n${i}`, name: `${'b'.repeat(196)}${String(i).padStart(4, '0')}`, offering: 'postgresql' }));
  app = mount(CombineBar, { target: document.body, props: { blocks, picking: true, onCombine: () => {}, onCancel: () => {} } });
  expect(document.querySelectorAll('[data-cb-pick]')).toHaveLength(2000);
  expect(document.querySelectorAll('ul.cb-items')).toHaveLength(1);
});
