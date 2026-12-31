// R12-30 (RC37): what Pacto found is listed once, by kind, each kind with its one flow: a release and an XRD go through
// the offer flow, a portal's template is saved as a golden path and never offered as an offering.
import { it, expect } from 'vitest';
import { foundItems } from './catalog.ts';
import { FOUND_VERB } from '../flows/found.ts';

const off = (n: string, xrd: boolean) => ({ n, key: `off:${n}`, xrd }) as never;
const gp = (n: string, acceptable = true) => ({ n, key: `template:${n}`, acceptable }) as never;
it('every found item is listed once with the one flow of its kind', () => {
  const rows = foundItems({ found: [off('elasticache-redis', true), off('rds-postgres', true), off('nginx', false)], foundGp: [gp('springboot-service'), gp('objectstore-service', false)] });
  expect(new Set(rows.map((r) => r.key)).size).toBe(rows.length);
  for (const r of rows) {
    expect(r.flow, r.n).toBe(r.kind === 'template' ? 'golden-path' : 'offer');
    expect(r.verb, r.n).toBe(r.kind === 'template' ? FOUND_VERB['golden path'] : FOUND_VERB.offering);
  }
  expect(rows.map((r) => r.kind)).toEqual(['xrd', 'xrd', 'release', 'template', 'template']);
  expect(FOUND_VERB['golden path'], 'a template is never offered as an offering').not.toMatch(/offer/i);
});
