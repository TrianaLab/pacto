// R10-06 (RC64): every gate rule the gate form edits round-trips through the block it plans: the values a rule writes
// (ruleValues) read back (gateEdit) as the same rule, every typed field kept (a window's blocked days and hours, a
// rollout's waves, wait and budget), so a load with no edit plans no change and a typed value never vanishes.
import { it, expect } from 'vitest';
import { ruleValues, NEW_RULE } from './build.ts';
import { gateEdit, type EditRule } from './arrives.ts';

const FILLED: Record<string, EditRule> = {
  approval: { t: 'approval', n: 2, who: 'alice, bob' },
  readiness: { t: 'readiness', min: 80 },
  window: { t: 'window', days: ['sat', 'sun'], hours: '09:00-17:00' },
  policy: { t: 'policy', bundle: 'oci://reg/bundles/strict@sha256:' + 'a'.repeat(64) },
  progressive: { t: 'progressive', waves: '10,50,100', wait: '10m', budget: 20 },
  external: { t: 'external', prov: 'snyk' },
};
it.each(Object.keys(NEW_RULE))('%s: a filled rule reads back as written', (t) => {
  const r = FILLED[t] ?? NEW_RULE[t];
  const v = ruleValues(r, 'UTC');
  const back = gateEdit({ type: String(v.type), rule: '', block: 'b' }, v)?.rule;
  expect(back, t).toEqual(r);
  expect(ruleValues(back!, 'UTC'), `${t}: no edit, no change`).toEqual(v);
});
