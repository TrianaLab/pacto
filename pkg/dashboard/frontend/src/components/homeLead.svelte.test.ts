/**
 * Home's lead blocks of the approved mockup (#600 P37b): Now live, What Pacto did for you,
 * the platform row with Needs a decision, and Installations. Unknown is never positive:
 * no delivery, no run records or a failed read says unknown in words.
 */
import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import NowLive from './NowLive.svelte';
// @ts-expect-error — Svelte component has no declaration file
import PactoDid from './PactoDid.svelte';
// @ts-expect-error — Svelte component has no declaration file
import PlatformLead from './PlatformLead.svelte';
// @ts-expect-error — Svelte component has no declaration file
import Installations from './Installations.svelte';
import { api } from '../lib/api.ts';

let cleanup: (() => void) | null = null;
afterEach(() => { cleanup?.(); cleanup = null; vi.restoreAllMocks(); });
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function render(C: any, props: Record<string, unknown> = {}) {
  const target = document.createElement('div'); document.body.appendChild(target);
  const c = mount(C, { target, props });
  flushSync();
  cleanup = () => { unmount(c); target.remove(); };
  return target;
}
const settle = async () => { for (let i = 0; i < 8; i++) await Promise.resolve(); flushSync(); };

const inflight = (o = {}) => ({
  asOf: '2026-11-30T09:00:00Z', completeness: 'complete', moving: 3, atGate: 2, held: 4, needYou: 1,
  moves: [{ namespace: 'prod', name: 'op-1', stage: 'payments', service: 'payments', environment: 'prod', type: 'promote', toVersion: '1.3.9', phase: 'Running', at: '2026-11-30T09:31:00Z' }],
  decisions: [
    { namespace: 'prod', name: 'held-1', stage: 'billing', service: 'billing', type: 'promote', toVersion: '1.5.0', phase: 'Held', owners: ['team-billing'], mayDecide: false },
    { namespace: 'prod', name: 'held-2', stage: 'ledger', service: 'ledger', type: 'promote', phase: 'Held', mayDecide: true },
  ],
  ...o,
});

describe('NowLive', () => {
  beforeEach(() => { vi.spyOn(api, 'deliveryInflight').mockResolvedValue(inflight() as never); });

  it('counts what moves and links what needs you and each move', async () => {
    const t = render(NowLive, { delivery: true });
    await settle();
    const s = t.querySelector('[data-landmark="now-live"]')!;
    expect(s.querySelector('h2')?.textContent).toBe('Now live');
    expect(s.querySelector('.now-sum')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('→ 3 moving ⧗ 2 at a gate ▲ 4 held 1 needs you');
    expect(s.querySelector('.now-l a')?.textContent).toBe('payments 1.3.9 → prod');
    expect(s.querySelector('.now-l a')?.getAttribute('href')).toBe('#/delivery/changes/prod/op-1');
  });

  it('says unknown without delivery or when the read fails, never nothing moves', async () => {
    expect(render(NowLive, { delivery: false }).textContent).toContain('what moves is unknown');
    cleanup?.();
    vi.spyOn(api, 'deliveryInflight').mockRejectedValue(new Error('forbidden'));
    const t = render(NowLive, { delivery: true });
    await settle();
    expect(t.querySelector('[role="alert"]')?.textContent).toMatch(/could not be read: forbidden\. It is unknown/);
  });
});

describe('PactoDid', () => {
  it('words the last day of run records', async () => {
    vi.spyOn(api, 'stats').mockResolvedValue({ completeness: 'complete', totals: { changes: 2, gates: { clear: 1, blocked: 1, unverified: 0 },
      breakingCaught: { distinct: 1, runs: 1 }, consumersProtected: { count: 0, unknown: 0 }, environments: [{ operations: 3 }] } } as never);
    const t = render(PactoDid, { stats: true });
    await settle();
    expect([...t.querySelectorAll('.did-l li')].map((l) => l.textContent?.trim())).toEqual([
      '✓ 1 change went through the gate', '✓ 1 change stopped at a gate', '✓ 1 breaking change caught before shipping', '✓ 3 delivery operations recorded']);
    expect((api.stats as unknown as { mock: { calls: { window: string; since: string }[][] } }).mock.calls[0][0].window).toBe('7d');
  });

  it('is unknown with no run record or no repository', async () => {
    vi.spyOn(api, 'stats').mockResolvedValue({ completeness: 'empty', totals: undefined } as never);
    const t = render(PactoDid, { stats: true });
    await settle();
    expect(t.textContent).toContain('so what it did there is unknown');
    cleanup?.();
    expect(render(PactoDid, { stats: false }).textContent).toContain('Pacto keeps no run records here, so what it did is unknown.');
  });
});

describe('PlatformLead', () => {
  beforeEach(() => {
    vi.spyOn(api, 'deliveryInflight').mockResolvedValue(inflight() as never);
    vi.spyOn(api, 'fleetEntities').mockResolvedValue({ total: 5 } as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentNames: ['dev', 'prod'] } as never);
    vi.spyOn(api, 'deliveryInbox').mockResolvedValue({ ladder: { proposal: [{ name: 'perf' }], canConfirm: false, command: 'pacto delivery ladder confirm --proposal sha256:x' } } as never);
    vi.spyOn(api, 'stats').mockResolvedValue({ completeness: 'empty' } as never);
  });

  it('draws the platform, the decisions and what Pacto did in one row; Approve only where the decision counts', async () => {
    const t = render(PlatformLead, { delivery: true, stats: true, goldenPaths: 3, sources: 12 });
    await settle();
    expect([...t.querySelectorAll('.lead > [data-landmark]')].map((e) => e.getAttribute('data-landmark'))).toEqual(['platform-blocks-built', 'needs-decision', 'pacto-did']);
    expect([...t.querySelectorAll('.pb-l a')].map((a) => a.textContent)).toEqual(['Offerings5 declared', 'Golden paths3 declared', 'Environments2 with a Stage', 'Data sources12 connected']);
    const approve = [...t.querySelectorAll('button')].filter((b) => b.textContent === 'Approve') as HTMLButtonElement[];
    expect(approve.map((b) => b.disabled)).toEqual([true, false]);
    expect(approve[0].title).toBe('Only a person in team-billing may decide');
    const place = [...t.querySelectorAll('button')].find((b) => b.textContent === 'Confirm placement') as HTMLButtonElement;
    expect(place.disabled).toBe(true);
    expect(t.querySelector('[data-landmark="needs-decision"] h2')?.textContent).toBe('Needs a decision 3');
  });

  it('says unknown without delivery', async () => {
    const t = render(PlatformLead, { delivery: false, goldenPaths: 0, sources: 0 });
    await settle();
    expect(t.textContent).toContain('what waits for a decision is unknown');
    expect(t.querySelector('.pb-l li:nth-child(3)')?.textContent).toBe('Environmentsunknown');
  });
});

describe('Installations', () => {
  it('names this installation and its clusters, and its domains in a fold', () => {
    const t = render(Installations, { installation: { profile: { value: ['default'] }, clusters: { joined: 3, pending: 1 }, delivery: { enabled: true } },
      domains: [{ domain: 'payments', services: 4 }, { domain: '', services: 2 }] });
    expect(t.querySelector('.inst-c')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('This installation profile default 3 clusters · 1 waiting for approval delivers');
    expect(t.querySelector('[data-testid="installation-domains"]')?.textContent).toContain('payments (4)');
    cleanup?.();
    expect(render(Installations, {}).textContent).toContain('This host reports no installation, so it is unknown.');
  });
});
