// R12-07 (RC86): a shared block is offered only when the registry holds it and it fits the target. The property walks
// every combination of registry state, read state, environments and certificates, and asserts that whatever the Add list
// offers is held by the registry and covers every address the service would answer at through it.
import { describe, it, expect } from 'vitest';
import { sharedOffered, sharedFits, type SharedFacts } from './catalog.ts';
import { covers, hostFor } from '../prereq.ts';

const SVC = { name: 'payments-webhooks', envs: ['test', 'prod'] };
const DOMAINS = { test: 'test.apps.example.io', prod: 'prod.apps.example.io' };
const CERTS: (readonly string[] | undefined)[] = [undefined, [], ['bookings.apps.example.io'], ['*.test.apps.example.io'], ['*.test.apps.example.io', '*.prod.apps.example.io'], ['payments-webhooks.test.apps.example.io', 'payments-webhooks.prod.apps.example.io']];
const ENVS: string[][] = [[], ['test'], ['test', 'prod']];

describe('R12-07: the Add list offers a shared block only from the registry and only when it fits (RC86)', () => {
  const cases: { name: string; held: boolean; f?: SharedFacts }[] = [];
  let i = 0;
  for (const held of [true, false]) for (const certs of CERTS) for (const envs of ENVS) for (const domains of [undefined, DOMAINS]) cases.push({ name: `gw-${i++}`, held, f: { envs, domains, certs } });
  cases.push({ name: 'unread', held: true });
  const registry = Object.fromEntries(cases.filter((x) => x.held).map((x) => [x.name, `oci://reg/${x.name}`]));
  const facts = Object.fromEntries(cases.map((x) => [x.name, x.f]));
  const all = sharedOffered(cases.map((x) => ({ n: x.name })), registry, facts, SVC), offered = all.filter((x) => !x.why);

  it('every offered entry is registry-held and its certificate covers each address', () => {
    expect(offered.length).toBeGreaterThan(0);
    for (const { n } of offered) {
      expect(registry[n], `${n} is in the registry`).toBeTruthy();
      const f = facts[n]!;
      for (const e of SVC.envs.filter((x) => !f.envs.length || f.envs.includes(x))) {
        const h = hostFor(SVC.name, e, f.domains?.[e] ?? '');
        expect(f.certs!.some((c) => covers(c, h)), `${n} covers ${h}`).toBe(true);
      }
    }
  });
  it('every entry not offered says why', () => {
    for (const x of all.filter((y) => y.why)) expect(x.why).toMatch(/^not offered/);
    expect(all.find((x) => x.n === 'unread')?.why).toMatch(/not read/);
  });
  it('the audit case: a gateway whose certificate covers only bookings is not offered', () => {
    expect(sharedFits(SVC, { envs: ['test', 'prod'], domains: DOMAINS, certs: ['bookings.apps.example.io'] })).toBe(false);
  });
  it('unknown never reads as fits: unread facts, no domains or no certificates are not offered', () => {
    expect(sharedFits(SVC, undefined)).toBe(false);
    expect(sharedFits(SVC, { envs: [], certs: ['*.test.apps.example.io'] })).toBe(false);
    expect(sharedFits(SVC, { envs: [], domains: DOMAINS })).toBe(false);
  });
});
