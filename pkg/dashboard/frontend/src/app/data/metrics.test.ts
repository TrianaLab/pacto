// round 3 W09 (RC13): one name and one unit per metric, the same list the server lists records for
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { METRIC, metricLabel } from './metrics.ts';
import { METRICS } from './api/ops.ts';

it('names every metric the server lists records for, once, with a unit', () => {
  const go = readFileSync(join(__dirname, '../../../../../runrecord/stats/behind.go'), 'utf8');
  const names = JSON.parse('[' + go.match(/var MetricNames = \[\]string\{([^}]*)\}/)![1] + ']');
  expect(Object.keys(METRIC).sort()).toEqual([...names].sort());
  expect([...METRICS].sort()).toEqual([...names].sort());
  const labels = Object.keys(METRIC).map((m) => metricLabel(m as never));
  expect(new Set(labels).size, 'one figure, one name').toBe(labels.length);
  for (const d of Object.values(METRIC)) expect(d.unit).toBeTruthy();
});
it('the per-view Metrics section names metrics only through the registry', () => {
  const src = readFileSync(join(__dirname, '../kit/Metrics.svelte'), 'utf8');
  expect(src).not.toMatch(/\[Metric, string\]\[\] = \[\[/);
  // its figures and labels come from the one per-object selector (R6-06), which names them through the registry
  expect(src).toMatch(/data\/metrics\.ts/);
  expect(readFileSync(join(__dirname, 'metrics.ts'), 'utf8')).toMatch(/metricLabel\(/);
});

// R5-39: one promotion, never "1 promotions"
import { metricSaid } from './metrics.ts';
import { it as itS, expect as exS } from 'vitest';
itS('says a count of one in the singular', () => {
  exS(metricSaid('promotions', 1)).toBe('promotion');
  exS(metricSaid('changes', 1)).toBe('change checked');
  exS(metricSaid('changeFailures', 1)).toBe('change failure');
  exS(metricSaid('promotions', 2)).toBe('promotions');
  exS(metricSaid('leadTime', 1, true)).toBe('typical lead time');
});

// R10-02 (RC13): the delivered figures count one environment set (the lead time's), a non-zero rate never reads 0%, and a
// chart's bucket unit is its axis's
import { deliveredOf, rateSaid, bucketUnit, leadGroupEnvs } from './metrics.ts';
it('the promotions, the change failure rate and the lead time count one environment set', () => {
  const env = (environment: string, of: number, bad: number, chainEnd = false) => ({ environment, chainEnd, failed: { count: bad, of }, changeFailures: { count: bad, of } });
  const envs = [env('test', 63, 1), env('prod', 52, 0, true)];
  const set = leadGroupEnvs(envs, 'chain-end');
  expect(set).toEqual(['prod']);
  expect(deliveredOf({ environments: envs }, 3600, set)).toEqual({ promotions: 52, cfr: { rate: 0, bad: 0, of: 52 }, ttp: 3600 });
  expect(deliveredOf({ environments: envs }, 3600).promotions, 'no set: every environment').toBe(115);
});
it('a non-zero rate never reads 0%, and no promotion reads no rate', () => {
  expect(rateSaid({ rate: 0, bad: 4 })).toBe('under 1%');
  expect(rateSaid({ rate: 0, bad: 0 })).toBe('0%');
  expect(rateSaid({ rate: 3, bad: 4 })).toBe('3%');
  expect(rateSaid({ rate: null, bad: 0 })).toBeNull();
});
it('a chart says the unit its buckets cover', () => {
  expect(bucketUnit([{ days: 1 }, { days: 1 }])).toBe('day');
  expect(bucketUnit([{ days: 7 }])).toBe('week');
});

// R11-02 (RC13): one coverage trend for the Metrics chart and Home's figures, from the run records only: a window whose
// records carry no coverage draws no line anywhere (the page once added the snapshot as its last point)
import { coverageTrend, completePercent } from './metrics.ts';
describe('coverageTrend (R11-02)', () => {
  it('reads the records only, and says unknown when none carries coverage', () => {
    expect(coverageTrend([{}, { coverage: null }]).known).toBe(false);
    const t = coverageTrend([{}, { coverage: { contracts: { judged: 4, fullyDescribed: 3 } } }]);
    expect([t.known, t.complete]).toEqual([true, [null, 75]]);
    expect(completePercent({ judged: 0 })).toBeNull();
  });
});
