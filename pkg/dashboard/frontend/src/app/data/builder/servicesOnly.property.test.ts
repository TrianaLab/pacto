// #706 W3 P2: the service picker lists services only. One selector (servicesOnly) reads the served entity rows: over
// generated fleets, no offering, no service that provides an offering (the platform service behind it, a gateway's
// backing offering), no golden path and no raw key passes, and every plain service passes once.
import { describe, it, expect } from 'vitest';
import { servicesOnly, type ServiceRow } from './reads.ts';

function fleet(n: number, seed: number): ServiceRow[] {
  let x = seed; const rnd = () => ((x = (x * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
  return Array.from({ length: n }, (_, i) => {
    const r = rnd(), label = `${'svc'.repeat(1 + (i % 60))}-${i}`;
    if (r < 0.15) return { kind: 'offering', label };
    if (r < 0.3) return { kind: 'service', label, offering: rnd() < 0.5 ? 'gateway' : 'postgresql' };
    if (r < 0.4) return { kind: 'service', label, template: true };
    if (r < 0.5) return { kind: 'service', label: rnd() < 0.5 ? `k8s:shop/${label}` : `shop/${label}` };
    return { kind: 'service', label };
  });
}

describe('servicesOnly: the service picker lists services only', () => {
  it.each([1, 7, 42, 1999])('seed %i over 3,000 rows', (seed) => {
    const rows = fleet(3000, seed), got = servicesOnly(rows);
    for (const r of got) {
      expect(r.kind).toBe('service');
      expect(r.offering ?? '').toBe('');
      expect(r.template ?? false).toBe(false);
      expect(r.label).not.toMatch(/[:/]/);
    }
    const plain = rows.filter((r) => r.kind === 'service' && !r.offering && !r.template && !/[:/]/.test(r.label));
    expect(got.map((r) => r.label)).toEqual(plain.map((r) => r.label));
  });
});
