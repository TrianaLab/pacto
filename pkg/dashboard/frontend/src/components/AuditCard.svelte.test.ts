/**
 * The Audit card (#640): the three newest events of one object, the code under a
 * refused entry, a published row linking Change analysis from the revision before it,
 * rows that stay mounted when a new one arrives, and honest unknown and absent states.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';

const { audit } = vi.hoisted(() => ({ audit: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { audit: (...a: unknown[]) => audit(...a) } };
});
import { ApiError } from '../lib/api.ts';
// @ts-expect-error — Svelte component has no declaration file
import AuditCard from './AuditCard.svelte';

const AGENT = 'agent:refunds-agent on behalf of alice@acme.io';
const ev = (o: Record<string, unknown>) => ({ registry: 'demo.pacto.local', repository: 'payments-api', kind: 'k', verdict: 'verified', object: 'payments-api', actor: AGENT, ...o });
const refused = ev({ digest: 'sha256:r', action: 'refused', code: 'DependencyRangeBroken', subject: 'sha256:5', tags: ['5.0.0'], time: '2026-11-29T09:41:01Z' });
const proposed = ev({ digest: 'sha256:5', action: 'proposed', tags: ['5.0.0'], verdict: 'unsigned', time: '2026-11-29T09:41:00Z' });
const published = ev({ digest: 'sha256:43', action: 'published', tags: ['4.3.0'], time: '2026-11-29T09:42:00Z' });
const page = (events: unknown[], completeness = 'complete') => ({ events, completeness, asOf: '2026-11-29T09:43:00Z', total: events.length });

async function settle() { for (let i = 0; i < 6; i++) { await tick(); await Promise.resolve(); } flushSync(); }
async function render(props: Record<string, unknown>) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const c = mount(AuditCard, { target, props: { object: 'payments-api', ...props } });
  await settle();
  return { target, destroy: () => { unmount(c); target.remove(); } };
}
const rows = (t: HTMLElement) => [...t.querySelectorAll('[data-testid="audit-card-row"]')];

describe('AuditCard', () => {
  beforeEach(() => audit.mockReset());

  it('lists the newest events with the code under a refused entry and the agent named as one', async () => {
    audit.mockResolvedValue(page([refused, proposed]));
    const v = await render({});
    expect(audit).toHaveBeenCalledWith({ object: ['payments-api'], limit: 3 });
    const [r, p] = rows(v.target);
    expect(r.textContent).toContain('an agent on behalf of alice@acme.io');
    expect(r.textContent).toContain('refused');
    expect(r.querySelector('[data-testid="audit-card-code"]')!.textContent).toBe('DependencyRangeBroken');
    expect(p.querySelector('[data-testid="audit-card-code"]')).toBeNull();
    expect(p.textContent).toContain('payments-api@5.0.0');
    expect(v.target.querySelector('a.ac-all')!.getAttribute('href')).toBe('#/audit?object=payments-api');
    v.destroy();
  });

  it('links a published revision to Change analysis from the one before it', async () => {
    audit.mockResolvedValue(page([published, refused]));
    const revisions = [{ key: 'payments-api@sha256:42', label: '4.2.0' }, { key: 'payments-api@sha256:43', label: '4.3.0' }];
    const v = await render({ serviceKey: 'payments-api', revisions });
    const [pub, ref] = rows(v.target).map((r) => r.querySelector('a.ac-obj')!.getAttribute('href'));
    expect(pub).toBe('#/fleet/changes/payments-api?old=payments-api%40sha256%3A42&new=payments-api%40sha256%3A43');
    expect(ref).toBe('#/audit?object=payments-api&focus=sha256%3Ar');
    v.destroy();
  });

  it('inserts a new row in place without remounting the others', async () => {
    audit.mockResolvedValue(page([refused, proposed]));
    const target = document.createElement('div');
    document.body.appendChild(target);
    const props = $state({ object: 'payments-api', refreshTick: 0 });
    const c = mount(AuditCard, { target, props });
    await settle();
    const kept = rows(target)[0];
    audit.mockResolvedValue(page([published, refused, proposed]));
    props.refreshTick = 1;
    await settle();
    expect(rows(target)).toHaveLength(3);
    expect(rows(target)[1]).toBe(kept);
    unmount(c);
    target.remove();
  });

  it('says unknown when the read fails, hides when no Audit log is served and warns on a partial answer', async () => {
    audit.mockRejectedValue(new Error('down'));
    let v = await render({});
    expect(v.target.querySelector('[data-testid="audit-card-unknown"]')).toBeTruthy();
    v.destroy();
    audit.mockRejectedValue(new ApiError(404, 'not found'));
    v = await render({});
    expect(v.target.querySelector('[data-testid="audit-card"]')).toBeNull();
    v.destroy();
    audit.mockResolvedValue(page([], 'partial'));
    v = await render({});
    expect(v.target.querySelector('[data-testid="audit-card-partial"]')).toBeTruthy();
    expect(v.target.textContent).toContain('holds nothing about payments-api');
    v.destroy();
  });
});
