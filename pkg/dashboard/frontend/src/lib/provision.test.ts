import { describe, it, expect } from 'vitest';
import { provisionRows, provisionSummary } from './provision.ts';

import type { components } from './generated/schema.ts';

type Change = components['schemas']['Delivery.ProvisionChange'];
const change = (over: Partial<Change>): Change => ({ action: 'update', configuration: 'db', deletionPolicy: 'Delete', name: 'n', namespace: 'pay', offering: 'postgresql', ...over });

describe('provisionRows', () => {
  it('deletes and destructive changes come first', () => {
    const rows = provisionRows({ provision: { environment: 'staging', changes: [
      change({ name: 'a-create', action: 'create' }),
      change({ name: 'b-shrink', action: 'update', destructive: true, stateful: true, deletionPolicy: 'Orphan' }),
      change({ name: 'c-update', action: 'update' }),
      change({ name: 'd-delete', action: 'delete' }),
    ] } });
    expect(rows.map((r) => r.name)).toEqual(['b-shrink', 'd-delete', 'a-create', 'c-update']);
    expect(rows[0].question).toBe('A person decides: update of a stateful resource (deletionPolicy Orphan).');
    expect(rows[1].question).toBe('');
    expect(rows[0].where).toBe('pay/b-shrink');
  });

  it('empty kind reads set by the provider\'s adapter', () => {
    const [created, reported] = provisionRows({ provision: { environment: 'staging', changes: [
      change({ action: 'create' }), change({ action: 'update', kind: 'XPostgreSQL', class: 'small', fields: ['size'] }),
    ] } });
    expect(created.kind).toBe("set by the provider's adapter");
    expect(reported.kind).toBe('XPostgreSQL');
    expect([created.reported, reported.reported]).toEqual([false, true]);
    expect(reported.fields).toBe('size');
  });

  it('a plan without provisioning has no rows', () => {
    expect(provisionRows({})).toEqual([]);
    expect(provisionRows(null)).toEqual([]);
  });
});

describe('provision plan wording', () => {
  it('the switch that hands a wrapped workload to the adapter says so', () => {
    const [row] = provisionRows({ provision: { environment: 'prod', changes: [change({ action: 'update', wrap: 'manage' })] } });
    expect(row.question).toContain('Starts managing a wrapped workload that runs now');
  });

  it('a count is never the whole while some changes are not known', () => {
    expect(provisionSummary(0, 1)).toBe('resource changes not known');
    expect(provisionSummary(20, 1)).toBe('20 resource changes known, more may follow');
    expect(provisionSummary(1, 0)).toBe('1 resource change');
  });
});
