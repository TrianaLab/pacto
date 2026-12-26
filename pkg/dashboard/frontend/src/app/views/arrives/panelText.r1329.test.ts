// R13-29 (RC67): panel text reads the schema and the draft through one rule. A block the person placed reads as new in the
// draft, never "not published"; an offering's page says what a service may set from the same list in both places (its
// settable parameters, else "nothing: the platform fixes every value"), never "fixes every value" beside "the parameters
// below".
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const src = (f: string) => readFileSync(join(__dirname, '../..', f), 'utf8');
it('the builder labels a placed block from the draft', () => {
  expect(src('views/arrives/ServiceBuilder.svelte')).not.toMatch(/!n\.pub \? 'not published'/);
});
it('an offering page says what a service may set from one list', () => {
  const s = src('views/offerings/ViewOffering.svelte');
  const said = [...s.matchAll(/o\.tune\.length \?/g)].length;
  expect(said, 'both sentences read o.tune').toBeGreaterThanOrEqual(2);
  expect(s).toMatch(/\{#snippet summary\(\)\}\{o\.tune\.length \? 'the parameters below; anything else is refused' : 'nothing: the platform fixes every value'\}/);
});
