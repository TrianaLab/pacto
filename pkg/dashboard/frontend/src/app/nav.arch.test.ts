// #706 4.1: one nav list. The sidebar is ui.svelte.ts NAV, drawn by Frame.svelte alone: no other component renders a
// sidebar entry (a[data-route]), and Frame writes no route of its own, so a second list can never drift from NAV.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const svelte = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? svelte(p) : f.endsWith('.svelte') ? [p] : []; });

describe('one nav list (#706 4.1)', () => {
  it('no component but Frame draws a sidebar entry', () => {
    const bad = svelte(APP).filter((f) => !f.endsWith('/Frame.svelte') && /<a\b[^>]*\bdata-route=/.test(readFileSync(f, 'utf8'))).map((f) => relative(APP, f));
    expect(bad).toEqual([]);
  });
  it('Frame writes no route of its own: every entry is a row of NAV', () => {
    const src = readFileSync(join(APP, 'Frame.svelte'), 'utf8');
    expect(src.match(/data-route="[^"{]+"/g) ?? []).toEqual([]);
    expect(src.match(/data-nav-new/g) ?? []).toEqual([]);
    expect(src).toMatch(/\{#each rows as n \(n\.route\)\}/);
  });
});
