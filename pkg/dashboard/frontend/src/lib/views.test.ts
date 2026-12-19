import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { AREAS } from '../app/router.ts';
import { navKey } from '../app/ui.svelte.ts';

/**
 * The view inventory (views.yaml, #600): one entry per router area and sidebar item, saying what it answers, which
 * sidebar item it lights and its CLI and MCP equivalent. A new area or sidebar item without an entry fails, and every
 * entry names its terminal and agent answer or why it has none. internal/cli/surface_parity_test.go checks the other
 * side: the commands and tools named here exist, and no parity reason cites a page this record does not name.
 */

interface Entry { id: string; kind: string; view?: string; url?: string; nav: string; question: string; cli?: string; mcp?: string; reason?: string }

const ROOT = process.cwd(); // vitest runs from the frontend package root
const entries = (load(readFileSync(join(ROOT, 'views.yaml'), 'utf8')) as { entries: Entry[] }).entries;
const of = (kind: string) => entries.filter((e) => e.kind === kind);
const areaOf = (view: string) => (view === 'home' ? '' : view);
/** The sidebar items of the frame, by their data-route. */
const sidebar = [...readFileSync(join(ROOT, 'src/app/Frame.svelte'), 'utf8').matchAll(/<a [^>]*href="#\/[^"]*" data-route="([a-z-]+)"/g)].map((m) => m[1]);

describe('views.yaml', () => {
  it('every router area has an entry, and every route entry an area', () => {
    const listed = of('route').map((e) => areaOf(e.view ?? ''));
    expect(Object.keys(AREAS).filter((k) => !listed.includes(k)), 'areas with no entry').toEqual([]);
    expect(listed.filter((k) => !(k in AREAS)), 'route entries naming no area').toEqual([]);
  });

  it('every sidebar item has an entry, and every nav entry a sidebar item', () => {
    expect(sidebar.length).toBe(8);
    const listed = of('nav').map((e) => e.nav);
    expect(sidebar.filter((k) => !listed.includes(k)), 'sidebar items with no entry').toEqual([]);
    expect(listed.filter((k) => !sidebar.includes(k)), 'nav entries naming no sidebar item').toEqual([]);
  });

  it('a route lights the sidebar item it names, and opens on its own area', () => {
    for (const e of of('route')) {
      expect(sidebar, `${e.id} nav`).toContain(e.nav);
      const path = (e.url ?? '').replace(/^#/, '').split('?')[0];
      expect(navKey(path), `${e.id} lights`).toBe(e.nav);
    }
  });

  it('every entry names its CLI and MCP equivalent or a reason, once', () => {
    expect(new Set(entries.map((e) => e.id)).size, 'duplicate ids').toBe(entries.length);
    for (const e of entries) {
      expect(['route', 'nav'], `${e.id} kind`).toContain(e.kind);
      expect(e.question, `${e.id} question`).toBeTruthy();
      expect((e.cli && e.mcp) || e.reason, `${e.id} names neither a CLI and MCP equivalent nor a reason`).toBeTruthy();
    }
  });
});
