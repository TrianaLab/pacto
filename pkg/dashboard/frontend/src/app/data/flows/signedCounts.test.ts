// R8-08 (RC50): no count moves before the change is signed. A decision inside the 10 s Undo window keeps its to-do in the
// counts (the sidebar badge read 27 → 26 before anything was signed); it leaves them once the write answers, and an
// Undo inside the window leaves them as they were.
import { it, expect, vi } from 'vitest';
import { confirmOf, setHeld } from '../api/delivery.ts';
import { att } from '../attention.svelte.ts';

const held = [{ namespace: 'pay', name: 'payments-promote-2', service: 'payments-service', toVersion: '2.1.3', stage: 'payments-prod' }];
it('a decision leaves the counts only once it is written, never inside the Undo window', async () => {
  setHeld(held as never);
  let answer!: (v: unknown) => void;
  const decide = vi.fn(() => new Promise((ok) => (answer = ok)));
  confirmOf('approve:pay/payments-promote-2', { decide, cancel: vi.fn(), undo: vi.fn(), read: vi.fn(async () => null) } as never);
  for (let i = 0; i < 3; i++) await Promise.resolve();
  expect(att.acted, 'inside the window: still counted').not.toContain('pay/payments-promote-2');
  answer({});
  for (let i = 0; i < 5; i++) await Promise.resolve();
  expect(att.acted.some((k) => k.includes('payments-promote-2')), 'written: it leaves the counts').toBe(true);
});
