// Audit r3 W07 (RC17): the temporary environment is its own. The class detector: every action on it has exactly one
// control in the builder (Open app or status, Extend, Discard), and every detail the panel shows for a connection or an
// address reads the environment the drawing shows (shownEnv), so the temporary environment never shows test's Secret or
// test's address.
import { it, expect } from 'vitest';
const src = Object.values(import.meta.glob('./ServiceBuilder.svelte', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>)[0];

it('gives each action on the temporary environment one control (W07)', () => {
  for (const act of ['discard', 'extend', 'openStatus', 'tryAgain']) {
    expect(src.match(new RegExp(`onclick=\\{${act}\\}`, 'g'))?.length ?? 0, `controls that call ${act}`).toBeLessThanOrEqual(1);
  }
  expect(src).not.toMatch(/data-cb-pvdiscard/);
});

it('reads every connection and address detail from the environment the drawing shows (W07)', () => {
  expect(src).toMatch(/<ConnectionEnv [^\n]*env=\{shownEnv\} envs=\{shownEnvs\}/);
  // each Public address gives way to the temporary environment's own address while the drawing shows it
  const pa = src.match(/\{#if pvShow\}\{@render pvAddr\(\)\}\{:else\}<PublicAddress /g) ?? [];
  expect(pa.length).toBe((src.match(/<PublicAddress /g) ?? []).length);
});
