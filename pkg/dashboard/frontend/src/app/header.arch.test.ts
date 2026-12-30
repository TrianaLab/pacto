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
  it('the service page draws no To do card and no Next line', () => {
    const s = src(join(APP, 'views/entity/ViewService.svelte'));
    expect(s).not.toMatch(/<TodoRail\b|<NextStep\b/);
  });
});
