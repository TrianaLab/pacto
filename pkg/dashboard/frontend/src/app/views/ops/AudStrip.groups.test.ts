// R11-08 (RC33): operations (a restart, a freeze, a backup) count in their own Audit group, served by pkg/auditlog
// (GroupOperation, TestEveryOperationCountsInItsOwnGroup), never with the decisions. The strip's key names exactly the
// groups the server counts (facts audit.events.<group>), in its order, so a served group is never left out of the key.
import { it, expect } from 'vitest';
import KEYS from '../../data/testdata/facts-keys.json' with { type: 'json' };
import { REGISTRY } from '../../data/facts.registry.ts';
import { AUD_GROUPS } from './ops.ts';

const served = (KEYS as string[]).filter((k) => k.startsWith('audit.events.')).map((k) => k.slice('audit.events.'.length));

it('the operation group stands between the decisions and the warnings', () => {
  expect(AUD_GROUPS.map(([k]) => k)).toEqual(['pub', 'ok', 'op', 'warn', 'err', 'neutral']);
});
it('the key names every group the server counts, and the total names each as a part', () => {
  expect([...AUD_GROUPS.map(([k]) => k)].sort()).toEqual([...served].sort());
  expect(REGISTRY['audit.events'].parts).toEqual(AUD_GROUPS.map(([k]) => `audit.events.${k}`));
});
