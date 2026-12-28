// R11-07 (RC50): a gate changed on a step reaches the services with a Stage in the environment the step moves into (the gate
// panel's services.staged), never every service of its ladder; only a ladder whose path changed reaches the whole ladder.
import { it, expect } from 'vitest';
import { mapOf, edFrom, edGraph, edDropGate, type PlatformMap } from '../api/arrives.ts';
import { mapReach } from './mapReview.ts';

const meta = { asOf: '2026-12-24T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'staging', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'staging', 'prod'], services: 2, provenance: 'declared', source: 'stages',
    segments: [{ from: 'dev', to: 'staging', stages: 1, gates: [] },
      { from: 'staging', to: 'prod', stages: 1, gates: [{ type: 'check', rule: 'The contract check passes', state: 'clear', stages: 1, group: 'services' }] }] }] };

it('a gate taken off a step reaches the environment it moves into; a changed path reaches the ladder (R11-07)', () => {
  const m = mapOf(ENV as never) as NonNullable<PlatformMap>;
  const d = edFrom(m);
  expect(mapReach(m, edGraph(m, d), d)).toEqual({ paths: [], steps: [] });
  edDropGate(d, 'web', 'staging>prod', 'check');
  expect(mapReach(m, edGraph(m, d), d)).toEqual({ paths: [], steps: ['prod'] });
  d.ladders[0].path = ['dev', 'prod'];
  expect(mapReach(m, edGraph(m, d), d).paths).toEqual(['web']);
});
