// R11-14 (RC83): every panel a click outside or Esc closes keeps what the person typed or asks first. The map cards (class
// mt-card: MetroCore zooms out on a click outside them and on Esc) are found by walking every component; each must carry
// use:keepForm (kit/keep.ts), so a new card with a form cannot close silently.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') ? [p] : []; });
// a card that holds a form: a control of its own or a panel that edits (EnvCreate, EnvPanel, GateDialog, LadderPanel)
const FORM = /<(input|select|textarea)\b|<(EnvCreate|EnvPanel|GateDialog|LadderPanel)\b/;
it('every map card that holds a form carries use:keepForm', () => {
  const cards = walk(APP).filter((f) => FORM.test(readFileSync(f, 'utf8'))).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/<section\b[^>]*class="mt-card[^"]*"[^>]*>/g)].map((m) => [relative(APP, f), m[0]] as const));
  expect(cards.length).toBeGreaterThan(0);
  expect(cards.filter(([, tag]) => !/use:keepForm/.test(tag)).map(([f]) => f)).toEqual([]);
});
