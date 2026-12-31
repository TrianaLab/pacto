// R6-14 (rule 1.3), the class detector: a refusal a person reads never carries what the server adds for an agent (a
// pacto block get call, its MCP form, a pinned oci:// reference or a digest); the field to fill in stays
import { it, expect } from 'vitest';
import { refusalSaid, refusalLine } from './refusal.ts';
import { withoutAgentHints } from '../../lib/refusalText.ts';

const AGENT = /pacto_[a-z_]+|pacto block|--detail|oci:\/\/|sha256:/;
const msgs = [
  "adapter the region value is required by this offering and has no value; the adapter's fields and their values: pacto block get oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql-aws-rds@sha256:70a69bae6dca --detail schema (pacto_block_get {ref: oci://ghcr.io/trianalab/pacto/catalog/adapters/postgresql-aws-rds@sha256:70a69bae6dca, detail: schema}); also adapter security groups, adapter subnet group",
  'the offering pins oci://reg/x@sha256:abcd that is gone (pacto_block_list {kind: offering})',
  // refusal.ParamsHint, the end of an out-of-range or undeclared parameter's next step
  'database.replicas is outside the parameters of offering postgresql 16.2.0. Next: use a value of type integer, >= 1, <= 5; pacto block get oci://registry.example/platform/postgresql:16.2.0 --detail input_schema lists the parameters',
];
for (const m of msgs) it(`a person reads no agent hint: ${m.slice(0, 40)}…`, () => {
  for (const t of [withoutAgentHints(m), refusalSaid({ code: 'ParameterRequired', message: m, path: 'adapterValues.region' }).cause, refusalLine({ code: 'ParameterRequired', message: m })]) expect(t).not.toMatch(AGENT);
});
it('keeps the next step a person takes', () => {
  expect(withoutAgentHints(msgs[2])).toBe('database.replicas is outside the parameters of offering postgresql 16.2.0. Next: use a value of type integer, >= 1, <= 5');
});
it('keeps the field the person fills in', () => {
  expect(withoutAgentHints(msgs[0])).toBe('adapter the region value is required by this offering and has no value; also adapter security groups, adapter subnet group');
});
