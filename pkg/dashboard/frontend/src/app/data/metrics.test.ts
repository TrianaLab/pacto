// round 3 W09 (RC13): one name and one unit per metric, the same list the server lists records for
import { it, expect } from 'vitest';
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

// R11-02 (RC13): a non-zero rate never reads 0%, and a chart's bucket unit is its axis's. The delivered figures' environment
// set and denominator are the server's (examples/demo TestMetricsSurfacesReadOneSelector runs the reads on the demo and
// scale fleets); metrics.object.test.ts holds the strip and the Metrics page to the very same reads.
import { rateSaid, bucketUnit } from './metrics.ts';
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
