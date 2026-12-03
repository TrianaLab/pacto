/** The refusal header (#640, P7): a blocked answer's refusals, who proposed it and what to run next. */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const { audit } = vi.hoisted(() => ({ audit: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { audit: (...a: unknown[]) => audit(...a) } };
});
// @ts-expect-error — Svelte component has no declaration file
import RefusalHeader from './RefusalHeader.svelte';

const cli = 'pacto impact oci://demo.pacto.local/payments-api@sha256:42 oci://demo.pacto.local/payments-api@sha256:5';
const refusals = [
  { code: 'DependencyRangeBroken', subject: 'checkout-api', path: 'p', message: 'checkout-api runs and its range ^4.0 rejects payments-api 5.0.0', cli },
  { code: 'DependencyRangeBroken', subject: 'support-portal', path: 'p', message: 'support-portal runs and its range ^4.1 rejects payments-api 5.0.0', cli },
];

async function render(props: Record<string, unknown>) {
  const target = document.createElement('div');
  const c = mount(RefusalHeader, { target, props: { refusals, service: 'payments-api', version: '5.0.0', ...props } });
  for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); }
  flushSync();
  return { target, destroy: () => unmount(c) };
}

describe('RefusalHeader', () => {
  beforeEach(() => audit.mockReset());

  it('names the refusal, who proposed it, each code and the next command', async () => {
    audit.mockResolvedValue({ events: [{ registry: 'demo.pacto.local', repository: 'payments-api', digest: 'sha256:5', action: 'proposed', object: 'payments-api',
      actor: 'agent:refunds-agent on behalf of alice@acme.io', time: '2026-11-29T09:41:00Z', tags: ['5.0.0'] }] });
    const v = await render({ object: 'payments-api', proposal: 'oci://demo.pacto.local/payments-api@sha256:5', total: 3 });
    expect(audit).toHaveBeenCalledWith({ object: ['payments-api'], action: ['proposed'], limit: 10 });
    const h = v.target.querySelector('[data-testid="refusal-header"]')!;
    expect(h.querySelector('h2')!.textContent).toBe('Refused: payments-api 5.0.0');
    expect(h.textContent!.replace(/\s+/g, ' ')).toMatch(/Proposed by an agent for alice@acme\.io at \d{2}:\d{2}\. Nothing applied\./);
    expect([...h.querySelectorAll('[data-testid="refusal-code"]')].map((e) => e.textContent)).toEqual(['DependencyRangeBroken', 'DependencyRangeBroken']);
    expect(h.textContent).toContain('1 more refusal not shown.');
    expect([...h.querySelectorAll('.rh-next')].map((e) => e.textContent)).toEqual([`Next: ${cli}`]);
    v.destroy();
  });

  it('reads no Audit log without a proposal', async () => {
    const v = await render({});
    expect(audit).not.toHaveBeenCalled();
    expect(v.target.querySelector('[data-testid="actor-line"]')).toBeNull();
    expect(v.target.textContent).toContain('Nothing applied.');
    expect(v.target.textContent).not.toContain('not shown');
    v.destroy();
  });
});
