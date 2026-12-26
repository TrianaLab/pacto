// R13-18 (RC32): each narrowing of Home has exactly one control, in normal and full-screen modes alike. "Only problems",
// the Problems lens and "Show only the gaps" did one thing three ways and full screen dropped one of them. The class
// detector: every control that writes a narrowing key (?lens=, ?only=, ?gap=) is enumerated in the sources Home draws,
// and each narrowing has one writer, inside the map's controls, which every mode renders.
import { it, expect, describe } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { lensOf, LENSES, scopeSwitchSaid } from './scope.ts';

const read = (f: string) => readFileSync(join(__dirname, '..', f), 'utf8');
const map = read('map/FleetMap.svelte'), home = read('views/home/ViewHome.svelte');
const controls = map.slice(map.indexOf('{#snippet controls()}'), map.indexOf('{/snippet}', map.indexOf('{#snippet controls()}')));

describe('one control per narrowing (R13-18)', () => {
  it('draws the map controls in every mode: no full-screen branch around them', () => {
    const at = map.indexOf('{@render controls()}');
    expect(at).toBeGreaterThan(0);
    expect(map.slice(Math.max(0, at - 200), at)).not.toMatch(/\{#if !?fs\}[^{]*$/);
  });
  it('writes each narrowing key from one control', () => {
    // the problems narrowing: the Problems lens, one of the lens buttons; no Only problems button anywhere
    expect(Object.keys(LENSES).filter((k) => k === 'problems')).toHaveLength(1);
    expect(map + home).not.toMatch(/id="only-problems"|>Only problems</);
    expect((map + home).match(/only: only \? '' : '1'|only: '1'/g) ?? []).toHaveLength(0);
    // the gaps narrowing: one control, the map's Show choice Gaps only, inside the controls every mode draws
    expect((map + home).match(/id="kpi-gaps"/g) ?? []).toHaveLength(1);
    expect(controls).toMatch(/id="kpi-gaps"/);
    expect(home).not.toMatch(/gapsTool|tools=\{/);
    expect(home).toMatch(/<FleetMap [^>]*\bcanGaps\b/);
  });
  it('reads an old Only problems link as the Problems lens', () => {
    expect(lensOf(new URLSearchParams('only=1'))).toBe('problems');
    expect(lensOf(new URLSearchParams('lens=security&only=1'))).toBe('security');
    expect(lensOf(new URLSearchParams(''))).toBe('');
  });
});

describe('a switch of person says the scope it lands on (R13-18)', () => {
  it('names the new scope and why it widened', () => {
    expect(scopeSwitchSaid([], 'payments')).toBe('Now showing everything instead of payments: this person belongs to no team.');
    expect(scopeSwitchSaid(['orders'], '')).toBe('Now showing orders (your team).');
  });
});
