// R11-24 (RC40): a "+N more" / "N more" line names what the rest are ("192 more teams"), never a bare "+192 more". This walks
// every component and fails a template that draws a count followed by "more" and no noun. KNOWN lists the files that still
// do, with their owner lane; it only shrinks.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : /\.(svelte|ts)$/.test(f) && !f.endsWith('.test.ts') ? [p] : []; });
// a count drawn right before "more" that ends the text: `+${n} more`, {n} more<, `${a.length - 6} more`
export const bare = (s: string) => [...s.matchAll(/(?:\$\{[^}]+\}|\{[^}]+\})\s+more(?=\s*(?:[`'"<,.;)]|$))/gm)].length;
// announced to their lanes in round 12 (sources fixed its own: databox, vulns, attention, TouchedLens, Treemap)
const KNOWN: Record<string, string> = {
  'iso/scenes.ts': 'builder', 'kit/DelMenu.svelte': 'shell', 'kit/Focus.svelte': 'shell', 'kit/prompts.ts': 'ax',
  'views/arrives/ViewVuln.svelte': 'builder', 'views/changes/AggDiff.svelte': 'ax', 'views/changes/ViewChanges.svelte': 'ax', 'views/changes/changes.ts': 'ax',
  'views/delivery/EnvCreate.svelte': 'flows', 'views/delivery/GateDialog.svelte': 'ax', 'views/entity/ViewService.svelte': 'shell',
  'views/home/DrillCause.svelte': 'shell', 'views/home/OvFolds.svelte': 'shell',
};

describe('a rest count names its unit (R11-24)', () => {
  it('no component draws a bare "N more"', () => {
    const bad = files(APP).map((f) => relative(APP, f)).filter((f) => bare(readFileSync(join(APP, f), 'utf8')) > 0);
    expect(bad.filter((f) => !KNOWN[f])).toEqual([]);
    expect(Object.keys(KNOWN).filter((f) => !bad.includes(f)), 'fixed: delete it from KNOWN').toEqual([]);
  });
  it('catches the class (seeded)', () => {
    expect(bare('label: `+${a.length - 6} more`')).toBe(1);
    expect(bare('<li>{n} more</li>')).toBe(1);
    expect(bare('`Show ${moreSaid(items, 12, "more team")}`')).toBe(0);
    expect(bare('{plural(n, "more service")} run here')).toBe(0);
  });
});
