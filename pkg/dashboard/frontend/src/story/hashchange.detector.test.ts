// The dashboard's hashchange listeners read the event's addresses (new URL(e.oldURL) in main.ts, kit/zoom.ts,
// views/delivery/delivery.ts): a HashChangeEvent dispatched without them throws "Failed to construct 'URL'" in each.
// Every hashchange a script hands over carries oldURL and newURL, as a browser's does (cold test W8: the who-breaks
// story threw on every step).
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.test\./.test(f) ? [p] : []; });

it('every dispatched HashChangeEvent names both addresses', () => {
  const bad = files(SRC).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/new HashChangeEvent\(([^)]*)\)/g)].filter((m) => !/oldURL/.test(m[1]) || !/newURL/.test(m[1])).map((m) => `${relative(SRC, f)}: ${m[0]}`));
  expect(bad).toEqual([]);
});
