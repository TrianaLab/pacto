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

it('asks one permission for every action on the temporary environment, the one its start asks (pvWant)', () => {
  // a person on several teams has no owner default (/api/me owner ''): a preview of a new service with no owner started
  // through the reader's own permission, and an Extend or Discard asked of the preview's empty team was refused as unowned
  const acts = [...src.matchAll(/<Act action=\{([^]*?)\}\s[^>]*>/g)].map((m) => m[1]).filter((a) => /temporary environment'/.test(a));
  expect(acts.length, 'start, update, extend and discard').toBeGreaterThanOrEqual(4);
  for (const a of acts) expect(a, 'an action on the temporary environment').toMatch(/^pvWant\('(create|edit|remove)', '(a|the) temporary environment'\)$/);
});

it('reads every connection and address detail from the environment the drawing shows (W07)', () => {
  expect(src).toMatch(/<ConnectionEnv [^\n]*env=\{shownEnv\} envs=\{shownEnvs\}/);
  // each Public address gives way to the temporary environment's own address while the drawing shows it
  const pa = src.match(/\{#if pvShow\}\{@render pvAddr\(\)\}\{:else\}<PublicAddress /g) ?? [];
  expect(pa.length).toBe((src.match(/<PublicAddress /g) ?? []).length);
});

// audit r3 W07 (RC17): no label names a preview's prerelease: the release it tries is the version said
import { releaseOf } from '../../data/previews.ts';
import { arrivesWords } from '../../data/api/databox.ts';
it('names the release a preview tries, never its prerelease (W07)', () => {
  expect(releaseOf('1.9.0-preview.afcfc110')).toBe('1.9.0');
  expect(releaseOf('1.9.0')).toBe('1.9.0');
  expect(arrivesWords('1.9.0', '1.9.0-preview.afcfc110')).toBe('it comes with 1.9.0');
  expect(arrivesWords('1.9.0-preview.ab12', '1.8.0')).toBe('added in 1.8.0, it comes with 1.9.0');
});
