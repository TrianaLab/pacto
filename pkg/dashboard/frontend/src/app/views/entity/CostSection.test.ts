// CostSection prints a figure in the cost source's currency and never assumes one: no currency reads Unknown.
import { it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import CostSection from './CostSection.svelte';

it('uses the row currency and reads Unknown without one', () => {
  const t = document.createElement('div'); document.body.append(t);
  const app = mount(CostSection, { target: t, props: { scope: 's', rows: [['priced', 120, '', 'EUR'], ['bare', 50, '']] } });
  flushSync();
  const [priced, bare] = [...t.querySelectorAll('li')].map((li) => li.textContent || '');
  expect(priced).toContain('EUR');
  expect(bare).toContain('Unknown');
  expect(bare).toContain('OpenCost gave no currency for it');
  expect(t.textContent).not.toContain('USD');
  unmount(app); t.remove();
});
