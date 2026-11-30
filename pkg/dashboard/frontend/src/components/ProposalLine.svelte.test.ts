/** The proposal line (#640, Decision 9): the newest proposal nothing published since, read from the Audit log. */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const { audit } = vi.hoisted(() => ({ audit: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { audit: (...a: unknown[]) => audit(...a) } };
});
// @ts-expect-error — Svelte component has no declaration file
import ProposalLine from './ProposalLine.svelte';

const ev = (o: Record<string, unknown>) => ({ registry: 'demo.pacto.local', repository: 'payments-api', kind: 'k', verdict: 'unsigned', object: 'payments-api', actor: 'agent:refunds-agent on behalf of alice@acme.io', time: '2026-11-29T09:41:00Z', ...o });

async function render() {
  const target = document.createElement('div');
  const c = mount(ProposalLine, { target, props: { object: 'payments-api', serviceKey: 'payments-api', currentKey: 'payments-api@sha256:42' } });
  for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); }
  flushSync();
  return { target, destroy: () => unmount(c) };
}

describe('ProposalLine', () => {
  beforeEach(() => audit.mockReset());

  it('names the proposal, who proposed it and opens it', async () => {
    audit.mockResolvedValue({ events: [ev({ action: 'refused', digest: 'sha256:r', subject: 'sha256:5', code: 'X' }), ev({ action: 'proposed', digest: 'sha256:5', tags: ['5.0.0'] })] });
    const v = await render();
    expect(audit).toHaveBeenCalledWith({ object: ['payments-api'], action: ['proposed', 'published', 'refused'], limit: 10 });
    const line = v.target.querySelector('[data-testid="proposal-line"]')!;
    expect(line.textContent!.replace(/\s+/g, ' ')).toMatch(/^1 proposed change: 5\.0\.0\. Proposed by an agent for alice@acme\.io at \d{2}:\d{2}\. Open the proposal$/);
    expect(line.querySelector('a')!.getAttribute('href')).toBe('#/fleet/revisions/payments-api%40sha256%3A42?section=interfaces&against=oci%3A%2F%2Fdemo.pacto.local%2Fpayments-api%40sha256%3A5');
    expect(v.target.querySelector('[data-testid="proposal-open"]')!.getAttribute('href')).toBe('#/fleet/changes/payments-api?old=payments-api%40sha256%3A42&proposal=oci%3A%2F%2Fdemo.pacto.local%2Fpayments-api%40sha256%3A5');
    v.destroy();
  });

  it('shows nothing once the proposed version is published', async () => {
    audit.mockResolvedValue({ events: [ev({ action: 'published', digest: 'sha256:x', tags: ['5.0.0'] }), ev({ action: 'proposed', digest: 'sha256:5', tags: ['5.0.0'] })] });
    const v = await render();
    expect(v.target.querySelector('[data-testid="proposal-line"]')).toBeNull();
    v.destroy();
  });
});
