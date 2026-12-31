// Maintainer feedback 12: every Home figure has a Metrics section whose headline equals it (one selector, one value),
// with its breakdown by team, environment and domain, and the Home figure drills to that section.
import { describe, expect, it } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import HomeFigs from './HomeFigs.svelte';
import { FIG, HOME_FIGS, breakdown, figSection, figMatch, figComplete } from '../../kit/homeFigs.ts';
import { serveFacts, settle } from '../../data/facts.testkit.ts';

const counts = (matched: number, expectedOnly = 0) => ({ matched, expectedOnly, observedOnly: 0, insufficient: 0 });
const group = (kind: string, key: string, matched: number, eno: number, services: number, pc: number) => ({ kind, key, label: key, services, inferred: 0, percentComplete: pc, judged: 10, fullyDescribed: pc / 10, match: { completeness: 'complete', percent: matched + eno ? Math.floor((matched * 100) / (matched + eno)) : null, services: counts(matched, eno), dependencies: counts(0) }, attention: {}, r: 1, x: 0, y: 0 });
const map = {
  totals: { services: 12, inferred: 2, externals: 1, groups: 2, ribbons: 0 },
  match: { completeness: 'complete', percent: 75, services: counts(9, 3), dependencies: counts(0) },
  knowledge: { contractCompleteness: { judged: 10, fullyDescribed: 6 } },
} as never;
const by: { team: never[]; environment: never[]; domain: null } = { team: [group('team', 'payments', 3, 1, 4, 50), group('team', 'search', 6, 2, 8, 70)], environment: [group('environment', 'prod', 9, 3, 12, 60)], domain: null } as never;

describe('HomeFigs', () => {
  it('heads each section with the Home figure, then breaks it down', () => {
    const t = document.createElement('div');
    document.body.appendChild(t);
    const c = mount(HomeFigs, { target: t, props: { map, by, stats: null, labels: [] } });
    flushSync();
    for (const id of HOME_FIGS) {
      expect(t.querySelector(`[data-fig-headline="${id}"]`)?.textContent, id).toBe(FIG[id](map).value);
      expect(t.querySelectorAll(`#fig-${id} [data-fig-by="team"] li`).length, id).toBe(2);
    }
    expect(t.querySelector('#fig-match [data-fig-by="team"] li .v')?.textContent).toBe('75%');
    expect(t.querySelector('#fig-match')?.textContent).toContain('Unknown: Pacto could not read this grouping.');
    unmount(c); t.remove();
  });

  it('reads unknown, never a number, when the map is not read', async () => {
    serveFacts({}); // the server answers the services facts unknown
    for (const id of HOME_FIGS) void FIG[id](null);
    await settle();
    for (const id of HOME_FIGS) expect(FIG[id](null).value).toBe('Unknown');
    expect(breakdown('complete', 'team', by.team as never).map((r) => r.text)).toEqual(['70%', '50%']);
  });

  it('says a share of nothing as none yet, never unknown: the answer is known (settled means known)', async () => {
    serveFacts({ match: { known: true, total: 0, rows: [], unit: 'percent' }, complete: { known: true, total: 0, rows: [], unit: 'percent' } });
    void figMatch(); void figComplete();
    await settle();
    for (const f of [figMatch(), figComplete()]) { expect(f.value).toBe('None yet'); expect(f.label).not.toMatch(/unknown|could not read/i); }
  });

  it('is where Home\'s link to fleet size, match and completeness drills to', () => {
    const src = readFileSync(join(process.cwd(), 'src/app/views/home/ViewHome.svelte'), 'utf8');
    expect(src).toContain(`figSection('services')`);
    expect(HOME_FIGS).toEqual(['services', 'match', 'complete']);
    expect(figSection('match')).toBe('#/metrics?fig=match');
  });
});
