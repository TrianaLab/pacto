// #706 4.1 rule 5: a page's one next action is its header's primary, shown once. No page that draws a header (PageHeader)
// also draws the "Next:" line (kit/NextStep) that restates it, and the service page draws no To do card beside it.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const svelte = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? svelte(p) : f.endsWith('.svelte') ? [p] : []; });
const src = (f: string) => readFileSync(f, 'utf8').replace(/<!--[\s\S]*?-->/g, '');

describe('one next action per page (#706 4.1)', () => {
  it('no page with a header draws a Next line', () => {
    const bad = svelte(APP).filter((f) => { const s = src(f); return /<PageHeader\b/.test(s) && /<NextStep\b/.test(s); }).map((f) => relative(APP, f));
    expect(bad).toEqual([]);
  });
  // the one primary is the header's primary snippet (PageHeader draws it once, after the actions): no page's actions or
  // actions2 snippet gives a button the primary class, whichever branch draws, so a page never shows two (a template service
  // its owner may edit drew Use this template and Edit both primary). A dialog an action opens keeps its own primary.
  it('no header page draws a primary in its actions', () => {
    const body = (s: string, open: string) => { const out: string[] = []; let i = 0; while ((i = s.indexOf(open, i)) >= 0) { let d = 0, j = s.length; const re = /\{#snippet\b|\{\/snippet\}/g; re.lastIndex = i; let m; while ((m = re.exec(s))) { d += m[0] === '{/snippet}' ? -1 : 1; if (!d) { j = m.index; break; } } out.push(s.slice(i + open.length, j)); i = j; } return out; };
    const cls = /class=(?:"[^"]*\bprimary\b|\{[^}]*\bprimary\b)/;
    const bad = svelte(APP).flatMap((f) => { const s = src(f); if (!/<PageHeader\b/.test(s)) return []; return [...body(s, '{#snippet actions()}'), ...body(s, '{#snippet actions2()}')].filter((b) => cls.test(b.replace(/<dialog\b[\s\S]*?<\/dialog>/g, ''))).map(() => relative(APP, f)); });
    expect(bad).toEqual([]);
  });
  it('the service page draws no To do card and no Next line', () => {
    const s = src(join(APP, 'views/entity/ViewService.svelte'));
    expect(s).not.toMatch(/<TodoRail\b|<NextStep\b/);
  });
});
