// The conformance table's form column for the placement in a system namespace row (pkg/block/testdata/conformance.yaml,
// #600 M15r): the environment create flow writes its placement into the platform map draft, Review and publish plans it
// with the ladders, and the plan's NamespaceNotOwned refusal shows with its code; nothing can be published.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import BuildEnvironments from './BuildEnvironments.svelte';
import { route } from '../../router.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { mapOf, edFrom, edAddEnvFrom, edSave, type PlatformMap } from '../../data/api/arrives.ts';
import { MAP_WORDS } from '../../kit/vocab.ts';
import type { Route } from '../../router.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); edSave(null); document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const meta = { asOf: '2026-12-10T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'dev', to: 'prod', gates: [] }] }] };

it('shows the plan\'s NamespaceNotOwned refusal for a placement in kube-system', async () => {
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { uid: 'h', name: 'hub' }, clusters: [] } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  const plan = vi.spyOn(api, 'blockPlan').mockImplementation(((c: { kind: string; name: string }) => Promise.resolve(c.kind === 'placement'
    ? { kind: 'placement', name: c.name, declarations: '', refusals: [{ code: 'NamespaceNotOwned', path: 'values.target.namespace', message: 'kube-system is a system namespace' }] }
    : { kind: c.kind, name: c.name, declarations: '', intentDigest: 'sha256:l', refusals: [] })) as never);
  const m: NonNullable<PlatformMap> = mapOf(ENV as never);
  const d = edFrom(m);
  expect(edAddEnvFrom(d, { name: 'staging', joins: { web: 'dev' }, cluster: 'hub', ns: 'kube-system' })).toBeNull();
  edSave(d);
  const r = route('#/build/environments?step=3');
  if (r.kind !== 'area') throw new Error('no area');
  const g = document.createElement('div'); document.body.append(g);
  apps.push(mount(BuildEnvironments, { target: g, props: { route: r.route as Route, map: m } }));
  await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'placement', values: { environment: 'staging', target: { cluster: 'hub', namespace: 'kube-system' } } }));
  expect([...g.querySelectorAll('.callout.err .mono')].map((x) => x.textContent)).toContain('NamespaceNotOwned');
  expect([...g.querySelectorAll<HTMLButtonElement>('button')].some((b) => b.textContent === MAP_WORDS.publish && !b.disabled)).toBe(false);
});
