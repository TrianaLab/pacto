import { describe, it, expect } from 'vitest';
import { provisionRows } from './provision.ts';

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
