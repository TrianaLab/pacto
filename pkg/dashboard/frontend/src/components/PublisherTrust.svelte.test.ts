/**
 * Publisher trust on Published (#600 P35): what every version is judged against, the
 * pinned signers and the signers waiting for a person, folded unless a signer waits.
 */
import { describe, it, expect, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { trustFn } = vi.hoisted(() => ({ trustFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { deliveryTrust: (...a: unknown[]) => trustFn(...a) } };
});

// @ts-expect-error — Svelte component has no declaration file
import PublisherTrust from './PublisherTrust.svelte';

const answer = (services: unknown[], extra: Record<string, unknown> = {}) => ({
  asOf: '2026-11-25T10:00:00Z', completeness: 'complete', ruleSource: 'rule',
  rule: { issuer: 'https://token.actions.githubusercontent.com', subject: 'repo:acme/*', repository: 'https://github.com/acme' },
  page: { total: services.length, offset: 0, limit: 20 }, services, ...extra,
});
const svc = (name: string, pending: unknown[] = []) => ({ service: { name }, pins: [], verdicts: [], pending });

async function render(a: unknown) {
  trustFn.mockResolvedValue(a);
  const el = document.body.appendChild(document.createElement('div'));
  const c = mount(PublisherTrust, { target: el, props: { query: { service: 'audit-log' } } });
  await vi.waitFor(() => expect(el.querySelector('[data-testid="trust-rule"]')).toBeTruthy());
  flushSync();
  return { el, done: () => { unmount(c); el.remove(); } };
}
const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();

describe('PublisherTrust', () => {
  it('asks with the page query and stays folded when nobody waits', async () => {
    const { el, done } = await render(answer([svc('audit-log')]));
    expect(trustFn).toHaveBeenCalledWith({ service: 'audit-log' });
    expect((el.querySelector('[data-testid="publisher-trust"]') as HTMLDetailsElement).open).toBe(false);
    expect(text(el.querySelector('[data-testid="trust-rule"]'))).toContain('Every version is judged against the installation’s publisher rule.');
    expect(text(el)).toContain('No signer pinned.');
    done();
  });

  it('opens on a signer waiting for a person, with the decision to confirm it', async () => {
    const pending = { identity: { subject: 'https://github.com/acme/a/.github/workflows/hotfix.yml', issuer: 'x' }, namespace: 'prod', stage: 'audit-log', digest: 'sha256:1', reason: 'the rule does not cover it', operation: 'audit-log-trust-1' };
    const { el, done } = await render(answer([svc('audit-log', [pending])]));
    expect((el.querySelector('[data-testid="publisher-trust"]') as HTMLDetailsElement).open).toBe(true);
    expect(text(el.querySelector('summary'))).toContain('1 waiting for a person');
    expect(el.querySelector('a[href="#/delivery/changes/prod/audit-log-trust-1"]')?.textContent).toBe('Confirm or refuse it');
    done();
  });

  it('says unknown when the trust settings could not be read, never a rule', async () => {
    const { el, done } = await render(answer([], { ruleSource: 'unknown', rule: undefined, noRule: 'the trust config could not be read' }));
    expect(text(el.querySelector('[data-testid="trust-rule"]'))).toContain('unknown: Pacto could not read the publisher trust settings');
    done();
  });
});
