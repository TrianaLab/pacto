// R11-08 (RC33), the property over the operation registry: every Stage or data box operation a person runs (data/flows/ops.ts,
// via 'stage') is counted in the Audit log's operation group, never with the decisions (approved, promoted or
// provisioned); a promotion is the decision it records, a rollback and emergency access are warnings. A new operation
// that lands in another group fails here.
import { it, expect } from 'vitest';
import { OPS } from '../../data/flows/ops.ts';
import { actGroup, AUD_GROUPS } from './ops.ts';

const NOT_OP: Record<string, string> = { promote: 'ok', rollback: 'warn', 'break-glass': 'warn' };
// the action id each operation's record carries (pkg/delivery types: pause is a freeze, resume an unfreeze)
const ACT: Record<string, string> = { pause: 'freeze', resume: 'unfreeze', 'scale-override': 'scale-override' };

it('the operation group is drawn with its own words', () => expect(AUD_GROUPS.map(([k]) => k)).toContain('op'));
it.each(Object.entries(OPS).filter(([, s]) => s.via === 'stage' && s.kind !== 'operation').map(([id]) => id))('%s is counted in its own group', (id) => {
  expect(actGroup(ACT[id] ?? id), id).toBe(NOT_OP[id] ?? 'op');
});
