import { describe, it, expect } from 'vitest';
import { sectionAuditHref, auditKeys } from './auditKeys.ts';
// R11-08 (RC33): an object's section opens the log on that object only, never an environment the reader did not choose
describe('sectionAuditHref (R11-08)', () => {
  it('filters on the object only', () => {
    const h = sectionAuditHref(['orders/database', 'orders/nightly'], {}, 'database of orders');
    const q = new URLSearchParams(h.split('?')[1]);
    expect(q.get('obj')).toBe('orders/database,orders/nightly');
    expect(q.has('env'), 'no environment the reader did not choose').toBe(false);
    expect(q.get('show')).toBe('all');
    // the section's own environment, when it reads one, so the log lists what the section lists
    expect(new URLSearchParams(sectionAuditHref(['payments-service'], { env: 'prod' }).split('?')[1]).get('env')).toBe('prod');
  });
});

describe('auditKeys', () => {
  it('files a data box and a Stage under their write keys', () => {
    expect(auditKeys('data/orders/db')).toEqual(['databox:orders/db']);
    expect(auditKeys('stage/orders/prod')).toEqual(['stage:prod/orders']);
  });
});
