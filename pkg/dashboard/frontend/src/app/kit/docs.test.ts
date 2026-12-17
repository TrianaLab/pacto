// "Learn more" links never break (release C backlog, maintainer 2026-12-17 12:15): every docs section a screen links to
// exists in docs/ (a heading's slug or an explicit {#id}), or is one the docs cut (#652) still has to create, listed in
// PENDING_652; and every level section of "Offer a building block to teams" has a screen linking to it.
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { LEVELS, GOLDEN_PATH, routeDocs, docsFor, docsHref, type DocRef } from './docs.ts';

const ROOT = join(process.cwd(), '..', '..', '..');
const file = (page: string) => (page.startsWith('integrations/kubernetes/') ? join(ROOT, 'integrations/kubernetes/docs', page.slice(24)) : join(ROOT, 'docs', page));
// mkdocs' default toc slug: lower case, punctuation dropped, spaces to hyphens; attr_list {#id} wins
const slug = (h: string) => h.toLowerCase().replace(/[^\w\- ]+/g, '').trim().replace(/[\s]+/g, '-');
function anchors(page: string): Set<string> | null {
  const f = file(page); if (!existsSync(f)) return null;
  const out = new Set<string>();
  for (const m of readFileSync(f, 'utf8').matchAll(/^#{1,6}\s+(.+?)\s*$/gm)) { const id = /\{[^}]*#([\w-]+)[^}]*\}\s*$/.exec(m[1]); out.add(id ? id[1] : slug(m[1])); }
  return out;
}
// The sections #652 (the docs cut) must create; this list only shrinks: an entry that now exists fails until removed.
const PENDING_652 = new Set<string>([
  'any-platform.md#data-sources',
  'any-platform.md#external-systems',
  'developers.md#service',
  'how-pacto-works.md#audit-log',
  'how-pacto-works.md#domains',
  'how-pacto-works.md#environments',
  'how-pacto-works.md#levels',
  'how-pacto-works.md#owners',
  'how-pacto-works.md#see-your-platform',
  'impact-what-if.md#see-who-a-change-affects',
  'integrations/kubernetes/access-and-security.md#settings',
  'integrations/kubernetes/delivery-operations.md#deliver-a-change',
  'integrations/kubernetes/delivery-operations.md#ladders',
  'integrations/kubernetes/delivery-operations.md#stages',
  'investigate-a-problem.md#metrics',
  'investigate-a-problem.md#vulnerabilities',
  'multi-cluster.md#clusters',
  'offer-a-building-block.md#adapter',
  'offer-a-building-block.md#golden-path',
  'offer-a-building-block.md#interface',
  'offer-a-building-block.md#offering',
  'offer-a-building-block.md#producer-and-scope',
]);
const key = (r: DocRef) => `${r.page}#${r.anchor}`;
const all = () => [...new Set([...routeDocs(), ...Object.values(LEVELS), GOLDEN_PATH].map(key))].sort();

describe('docs links', () => {
  it('point at a section that exists, or one #652 still has to create', () => {
    const missing = all().filter((k) => { const [p, a] = k.split('#'); return !anchors(p)?.has(a); });
    expect(missing.filter((k) => !PENDING_652.has(k)), 'a Learn more link points at a missing docs section').toEqual([]);
    expect([...PENDING_652].filter((k) => !missing.includes(k)), 'now in the docs: drop it from PENDING_652').toEqual([]);
  });
  it('link every level of "Offer a building block to teams" from a screen', () => {
    const linked = new Set(routeDocs().map(key));
    const levels = Object.values(LEVELS).filter((r) => r.page === 'offer-a-building-block.md');
    expect(levels.length).toBe(4);
    expect(levels.filter((r) => !linked.has(key(r))).map(key)).toEqual([]);
  });
  it('picks the section by the address and the installed release', () => {
    expect(docsFor('#/offerings/postgresql?x=1')).toBe(LEVELS.offering);
    expect(docsFor('#/build/offer/postgresql')).toBe(LEVELS.offering);
    expect(docsFor('#/nowhere').page).toBe('how-pacto-works.md');
    expect(docsHref(LEVELS.adapter, '4.6.1')).toBe('https://pacto.run/4.6.1/offer-a-building-block/#adapter');
    expect(docsHref(LEVELS.adapter, 'dev')).toBe('https://pacto.run/latest/offer-a-building-block/#adapter');
  });
});
