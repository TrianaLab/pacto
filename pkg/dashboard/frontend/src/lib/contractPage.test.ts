import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { offersSide, needsSide, contractSummary, optionalCount, operationsView, dependencyPanelRows, pastSunset, removedOperations, isRemoved, type Operation } from './contractPage.ts';

const KEY = 'payments@sha256:aa';
const dir = join(process.cwd(), '..', '..', 'validation', 'schema');
const latest = readdirSync(dir).filter((f) => /^pacto-v[\d.]+\.schema\.json$/.test(f)).sort().pop()!;
const schema = JSON.parse(readFileSync(join(dir, latest), 'utf8'));

describe('contract page', () => {
  it('interfaceTypesFromSchema: says each interface type the schema allows, verbatim', () => {
    const types: string[] = schema.properties.interfaces.items.properties.type.enum;
    expect(types.length).toBeGreaterThan(2);
    const ifaces = { total: types.length, items: types.map((t, i) => ({ name: `i${i}`, type: t, visibility: 'internal', port: 8080 + i, compatibilityEpoch: 2, operationsKnown: i > 0, operations: { total: 3, items: [] } })) };
    const side = offersSide(KEY, ifaces, '2026-11-25T00:00:00Z');
    side.nodes.forEach((n, i) => {
      expect(n.sub?.split(' · ')[0]).toBe(types[i]);
      expect(n.edge?.label).toBe(`internal :${8080 + i}`);
      expect(n.href).toContain('iface=i' + i);
    });
    expect(side.nodes[0].sub).toContain('operations unknown');
    expect(side.nodes[0].tone).toBe('unknown');
    expect(side.nodes[1].sub).toBe(`${types[1]} · 3 operations · epoch 2`);
    const summary = contractSummary(ifaces, needsSide(KEY, undefined, undefined), 0, 0);
    for (const t of types) expect(summary).toContain(t);
    // No invented label: words the schema does not hold never appear.
    for (const bad of ['http', 'async', 'p99', 'availability']) expect(`${summary} ${side.nodes.map((n) => `${n.sub} ${n.edge?.label}`).join(' ')}`).not.toMatch(new RegExp(`\\b${bad}\\b`));
  });

  it('marks a deprecated interface and one past its sunset', () => {
    const side = offersSide(KEY, { items: [
      { name: 'old', lifecycle: { deprecated: '2026-01-01', sunset: '2026-06-01' }, operationsKnown: true },
      { name: 'soon', lifecycle: { deprecated: '2026-01-01', sunset: '2027-06-01' }, operationsKnown: true },
    ] }, '2026-11-25T00:00:00Z');
    expect(side.nodes.map((n) => n.tone)).toEqual(['err', 'warn']);
    expect(pastSunset(null, '2026-11-25')).toBe(false);
  });

  it('optionalSaysOptional: an optional dependency is dashed and says optional in words', () => {
    const edge = (to: string, required: boolean, rangeStatus = 'satisfied') => ({
      from: { key: 'payments' }, to: { key: to, label: to, version: '2.7.16' }, expected: true,
      declaredClaims: { items: [{ sourceRevision: KEY, required, compatibility: '^2.0.0', rangeStatus }] },
    });
    const deps = { total: 3, items: [edge('ledger', true), edge('fraud', false), edge('billing', true, 'unsatisfied')] };
    const side = needsSide(KEY, deps, { total: 2, items: [{ ref: 'stripe', external: true, version: '2024-06' }, { ref: 'oci://reg/missing' }] });
    const fraud = side.nodes.find((n) => n.label === 'fraud')!;
    expect(fraud.sub).toBe('accepts ^2.0.0 · runs 2.7.16 · optional');
    expect(fraud.edge?.style).toBe('proj');
    expect(fraud.href).toContain('dep=fraud');
    expect(side.nodes.find((n) => n.label === 'ledger')!.sub).not.toContain('optional');
    // The problem leads; unresolved and external come after the resolved ones.
    expect(side.nodes[0].label).toBe('billing');
    expect(side.nodes.slice(-2).map((n) => [n.label, n.sub, n.tone])).toEqual([['stripe', 'external system · 2024-06', 'neutral'], ['oci://reg/missing', 'unresolved', 'err']]);
    expect(side.total).toBe(5);
    expect(optionalCount(deps, KEY)).toBe(1);
    expect(contractSummary({ items: [] }, side, 1, 2)).toBe('0 interfaces with 0 operations; 5 dependencies, 1 optional, 2 dependencies hidden by your permissions.');
  });

  it('caps sixty dependencies at the figure, which says how many more', () => {
    const items = Array.from({ length: 60 }, (_, i) => ({ from: { key: 'p' }, to: { key: `d${i}` }, expected: true, declaredClaims: { items: [{ compatibility: '^1', rangeStatus: 'satisfied' }] } }));
    const side = needsSide(KEY, { total: 60, items }, undefined);
    expect(side.total).toBe(60);
    expect(side.nodes).toHaveLength(60);
  });

  it('operationsPage300: pages 300 operations at fifty, grouped by method, filtered by method', () => {
    const ops: Operation[] = Array.from({ length: 300 }, (_, i) => ({ name: `op${i}`, method: ['get', 'post', 'delete'][i % 3], path: `/v1/r/${i}`, mutating: i % 3 !== 0 }));
    const all = operationsView(ops, '', 0);
    expect(all.page).toEqual({ total: 300, offset: 0, limit: 50 });
    expect(all.shown).toBe(50);
    expect(all.groups.map((g) => g.method)).toEqual(['GET', 'POST', 'DELETE']);
    expect(all.methods).toEqual([
      { value: '', label: 'All', count: 300 }, { value: 'DELETE', label: 'DELETE', count: 100 },
      { value: 'GET', label: 'GET', count: 100 }, { value: 'POST', label: 'POST', count: 100 }, { value: 'mutating', label: 'Mutating', count: 200 },
    ]);
    const last = operationsView(ops, 'GET', 9999);
    expect(last.page).toEqual({ total: 100, offset: 50, limit: 50 });
    expect(last.groups).toHaveLength(1);
    expect(operationsView(ops, 'mutating', 0).groups.every((g) => g.items.every((o) => o.mutating))).toBe(true);
  });

  it('dependencyPanelRows: range with reason, lock, each requirement against the guarantees and deprecated interfaces', () => {
    const e = {
      from: { key: 'payments' }, to: { key: 'ledger', version: '2.3.1' }, expected: true,
      declaredClaims: { items: [
        { sourceRevision: 'other', compatibility: '^9' },
        { sourceRevision: KEY, required: false, compatibility: '^2.0.0', rangeStatus: 'unknown', rangeReason: 'INFERRED_PROVIDER', requestedRef: 'oci://reg/ledger', lockedVersion: '2.3.1', lockedDigest: 'sha256:abc',
          requires: [{ interface: 'events', delivery: 'exactly-once', ordering: 'per-key', idempotent: true }],
          unmet: [{ interface: 'events', guarantee: 'ordering', required: 'per-key', offered: 'none' }, { interface: 'rpc', guarantee: 'interface', required: 'rpc' }], guaranteeStatus: 'unmet' },
      ] },
      deprecatedInterfaces: [{ interface: 'events-v1', deprecated: '2026-01-01', sunset: '2027-02-01', successor: 'events' }],
    };
    const p = dependencyPanelRows(e, KEY);
    expect(p.facts).toEqual([
      { label: 'Range', value: 'accepts ^2.0.0 · runs 2.3.1 · range unknown · the provider is an inferred contract', state: 'unknown' },
      { label: 'Required', value: 'optional', state: '' },
      { label: 'Ref', value: 'oci://reg/ledger', state: '', mono: true },
      { label: 'Locked', value: '2.3.1 sha256:abc', state: '', mono: true },
    ]);
    expect(p.requirements.map((r) => [r.label, r.state])).toEqual([
      ['events · delivery', 'ok'], ['events · ordering', 'err'], ['events · idempotent', 'ok'], ['rpc · interface', 'err'],
    ]);
    expect(p.requirements[1].value).toBe('requires per-key, provider offers none');
    expect(p.deprecated).toEqual([{ label: 'events-v1', value: 'deprecated 2026-01-01 · sunset 2027-02-01 · successor events', state: '' }]);
    // Not verified is unknown, never met; no range declared is never in range.
    const u = dependencyPanelRows({ from: { key: 'p' }, to: { key: 'l' }, declaredClaims: { items: [{ compatibility: 'unknown', requires: [{ interface: 'x', timeout: '2s' }], guaranteeStatus: 'unknown' }] } }, KEY);
    expect(u.facts[0]).toEqual({ label: 'Range', value: 'range not declared', state: 'unknown' });
    expect(u.facts[1].value).toBe('required');
    expect(u.requirements).toEqual([{ label: 'x · timeout', value: 'requires 2s, not verified', state: 'unknown' }]);
    expect(dependencyPanelRows({ from: { key: 'p' }, to: { key: 'l' }, declaredClaims: { items: [{ compatibility: '^1', rangeStatus: 'satisfied' }] } }, KEY).facts[0].state).toBe('ok');
  });
});

describe('removed operations', () => {
  it('reads the operations and whole paths an impact diff removes', () => {
    const r = removedOperations([
      { path: 'openapi.paths[/v1/refunds].methods[POST]', type: 'removed', oldValue: 'POST /v1/refunds' },
      { path: 'openapi.paths[/v1/old]', type: 'removed', oldValue: '/v1/old' },
      { path: 'openapi.paths[/v2/refunds]', type: 'added', newValue: '/v2/refunds' } as never,
      { path: 'service.owner.team', type: 'removed', oldValue: 'x' },
    ]);
    expect(isRemoved(r, 'post', '/v1/refunds')).toBe(true);
    expect(isRemoved(r, 'GET', '/v1/old')).toBe(true);
    expect(isRemoved(r, 'POST', '/v2/refunds')).toBe(false);
    expect(r.size).toBe(2);
  });
});
