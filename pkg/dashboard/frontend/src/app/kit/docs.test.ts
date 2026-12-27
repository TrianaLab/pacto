// "Learn more" links never break (release C backlog, maintainer 2026-12-17 12:15): every docs section a screen links to
// exists in docs/ (a heading's slug or an explicit {#id}), or is one the docs cut (#652) still has to create, listed in
// PENDING_652; and every level section of "Offer to teams" has a screen linking to it.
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
// R4-24 (RC42): no Learn more link 404s: its page is in docs/ and in the mkdocs nav (an unlisted page is never published),
// and its anchor ('' is the page itself) is one of the page's headings
const NAV = readFileSync(join(ROOT, 'mkdocs.yml'), 'utf8');
const key = (r: DocRef) => `${r.page}#${r.anchor}`;
const all = () => [...new Set([...routeDocs(), ...Object.values(LEVELS), GOLDEN_PATH].map(key))].sort();

describe('docs links', () => {
  it('point at a published page and a heading it has (no 404)', () => {
    const bad = all().filter((k) => { const [p, a] = k.split('#'); const h = anchors(p); return !h || !NAV.includes(`: ${p}`) || (!!a && !h.has(a)); });
    expect(bad, 'a Learn more link points at a page or section the docs do not publish').toEqual([]);
  });
  it('link every level of building from a screen', () => {
    const linked = new Set(routeDocs().map(key));
    expect(Object.values(LEVELS).filter((r) => !linked.has(key(r))).map(key)).toEqual([]);
  });
  it('picks the section by the address and the installed release', () => {
    expect(docsFor('#/offerings/postgresql?x=1')).toBe(LEVELS.offering);
    expect(docsFor('#/build/offer/postgresql')).toBe(LEVELS.offering);
    expect(docsFor('#/nowhere').page).toBe('fleet-map.md');
    // R5-30: a create flow's Learn more is the docs of what it creates
    expect(docsFor('#/build/new?goal=agent&step=3')).toMatchObject({ page: 'mcp-integration.md', anchor: 'pick-what-the-agent-may-do' });
    expect(docsFor('#/settings/agents').page).toBe('mcp-integration.md');
    expect(docsFor('#/build/new?goal=golden-path&step=1')).toBe(GOLDEN_PATH);
    expect(docsFor('#/build/new?goal=offer&step=1')).toBe(LEVELS.offering);
    expect(docsHref(LEVELS.adapter, '4.6.1')).toBe('https://pacto.run/4.6.1/interfaces-and-adapters/#how-a-provision-picks-the-adapter');
    expect(docsHref(LEVELS.offering, 'latest')).toBe('https://pacto.run/latest/platform-offerings/');
    expect(docsHref(LEVELS.offering, ''), 'before the server answers').toBe('https://pacto.run/latest/platform-offerings/');
  });
});

// R4-24 (RC42): a docs link written in place (the glossary, a Reference link) resolves by the same rule
import { readdirSync, statSync } from 'node:fs';
const srcFiles = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'generated' ? [] : srcFiles(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
// R8-36: one docs-version source: no source writes a pacto.run address itself (one link read /latest/, another the
// installed /4.6.1/); each goes through docsAt, whose page and heading must be published
it('every docs link goes through docsAt and resolves to a published page and heading', () => {
  const bad: string[] = [];
  for (const f of srcFiles(join(process.cwd(), 'src'))) {
    const s = readFileSync(f, 'utf8');
    if (!/app\/kit\/docs\.ts$/.test(f)) for (const m of s.matchAll(/https:\/\/pacto\.run\/[^'"`\s]*/g)) bad.push(`${f.split('/src/')[1]}: ${m[0]} is written by hand; use docsAt`);
    for (const m of s.matchAll(/docsAt\('([a-z0-9/.-]+\.md)'(?:,\s*'([\w-]+)')?\)/g)) {
      const h = anchors(m[1]);
      if (!h || !NAV.includes(`: ${m[1]}`) || (m[2] && !h.has(m[2]))) bad.push(`${f.split('/src/')[1]}: ${m[0]}`);
    }
  }
  expect(bad).toEqual([]);
});
