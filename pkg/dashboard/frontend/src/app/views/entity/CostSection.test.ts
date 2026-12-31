// CostSection: cost's one home is Metrics' Cost lens; a service or offering page links there and draws no amount.
import { it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import CostSection from './CostSection.svelte';

it('links to the Cost lens and draws no amount', () => {
  const t = document.createElement('div'); document.body.append(t);
  const app = mount(CostSection, { target: t, props: { scope: 's', by: 'offering' } });
  flushSync();
  expect(t.querySelector('a')?.getAttribute('href')).toBe('#/metrics?lens=cost&by=offering');
  expect(t.textContent).not.toMatch(/\d/);
  unmount(app); t.remove();
});
