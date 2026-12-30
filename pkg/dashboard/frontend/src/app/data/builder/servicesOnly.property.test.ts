// #706 W3 P2: the service picker lists services only. One selector (servicesOnly) reads the served entity rows: over
// generated fleets, no offering, no service that provides an offering (the platform service behind it, a gateway's
// backing offering), no golden path and no raw key passes, and every plain service passes once.
import { describe, it, expect } from 'vitest';
import { servicesOnly, namesOf, type ServiceRow } from './reads.ts';

// each generated row records, as it is made, whether a picker lists it: the oracle never re-reads the rule's expression
type Row = ServiceRow & { listed: boolean };
function fleet(n: number, seed: number): Row[] {
  let x = seed; const rnd = () => ((x = (x * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
  return Array.from({ length: n }, (_, i) => {
    const r = rnd(), label = `${'svc'.repeat(1 + (i % 60))}-${i}`;
    if (r < 0.15) return { kind: 'offering', label, listed: false };
    if (r < 0.3) return { kind: 'service', label, offering: rnd() < 0.5 ? 'gateway' : 'postgresql', listed: false };
    if (r < 0.4) return { kind: 'service', label, template: true, listed: false };
    if (r < 0.5) return { kind: 'service', label: rnd() < 0.5 ? `k8s:shop/${label}` : `shop/${label}`, listed: false };
    return { kind: 'service', label, listed: true };
  });
}

describe('servicesOnly: the service picker lists services only', () => {
  it.each([1, 7, 42, 1999])('seed %i over 3,000 rows', (seed) => {
    const rows = fleet(3000, seed);
    expect(servicesOnly(rows).map((r) => r.label)).toEqual(rows.filter((r) => r.listed).map((r) => r.label));
  });
});

describe('namesOf: more says the read stopped, never that rows were filtered', () => {
  it.each([1, 7, 42])('seed %i', (seed) => {
    const rows = fleet(500, seed);
    expect(rows.some((r) => !r.listed)).toBe(true);
    const done = namesOf(rows, rows.length);
    expect(done.more).toBe(false);
    expect(done.names.length).toBe(rows.filter((r) => r.listed).length);
    // an offering provider has a service page even though no picker lists it
    const provider = rows.find((r) => r.offering)!;
    expect(done.held).toContain(provider.label);
    expect(done.names).not.toContain(provider.label);
    expect(namesOf(rows, rows.length + 1).more).toBe(true);
  });
});
