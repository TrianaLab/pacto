/**
 * The Audit log section of every entity view (#600 amendment 2026-11-29): the object and
 * its children as the filter, the page's own rows, "Open in Audit log" carrying the filter,
 * nothing on a host without an Audit log and unknown (never "none") on a failed read.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { ApiError } from '../lib/api.ts';
import { auditScope, AUDIT_SECTION_OBJECTS } from '../lib/audit.ts';

// A plain stub rather than vi.fn: a spy's result tracking reports a refused read the
// component handles as unhandled.
const audit = vi.hoisted(() => ({ calls: [] as unknown[][], answer: (): Promise<unknown> => Promise.resolve(null) }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { audit: (...a: unknown[]) => { audit.calls.push(a); return audit.answer(); } } };
});

// @ts-expect-error — Svelte component has no declaration file
import AuditSection from './AuditSection.svelte';

const ev = (o: Record<string, unknown>) => ({ time: '2026-11-20T10:00:00Z', registry: 'ghcr.io', repository: 'acme/payments', kind: 'application/vnd.pacto.bundle.v1+tar', verdict: 'verified', object: 'payments', actor: 'ci', action: 'published', tags: ['1.0.0'], digest: 'sha256:' + '1'.repeat(64), ...o });

// A refusal that lands a moment later, as a real request does.
const rejectLater = (e: Error) => new Promise((_, rej) => setTimeout(() => rej(e), 5));

async function render(scope: unknown) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const c = mount(AuditSection, { target, props: { scope } });
  await vi.waitFor(() => { if (!audit.calls.length) throw new Error('not asked yet'); }, { timeout: 5000 });
  await Promise.resolve(); await Promise.resolve();
  flushSync();
  return { target, done: () => { unmount(c); target.remove(); } };
}

describe('auditScope', () => {
  it('names the object and its children for each entity kind', () => {
    expect(auditScope({ entity: { kind: 'service', key: 'shop/payments', label: 'payments' } })).toEqual({ objects: ['payments'], total: 1, label: 'payments' });
    expect(auditScope({ entity: { kind: 'revision', key: 'r', label: 'payments 1.2.0', version: '1.2.0' }, revision: { service: { label: 'payments' } } }))
      .toEqual({ objects: ['payments'], total: 1, label: 'payments 1.2.0', match: 'payments@1.2.0' });
    expect(auditScope({ entity: { kind: 'target', key: 't', label: 'prod/payments' }, target: { service: { label: 'payments' } } })?.objects).toEqual(['payments']);
    expect(auditScope({ entity: { kind: 'offering', key: 'postgresql', label: 'postgresql' } })?.objects).toEqual(['postgresql']);
    const items = Array.from({ length: 30 }, (_, i) => ({ label: `svc-${i}` }));
    const owner = auditScope({ entity: { kind: 'owner', key: 'team:a', label: 'team-a' }, owner: { services: { items, total: 45 } } })!;
    expect(owner.objects).toHaveLength(AUDIT_SECTION_OBJECTS);
    expect(owner.total).toBe(45);
    expect(auditScope({ entity: { kind: 'domain', key: 'd', label: 'd' }, domain: { services: { items: [], total: 0 } } })).toBeNull();
    expect(auditScope({})).toBeNull();
  });
});

describe('AuditSection', () => {
  beforeEach(() => { audit.calls = []; });

  it('reads the object filter, draws the page rows and opens the Audit log with the same filter', async () => {
    audit.answer = async () => ({ total: 2, events: [ev({}), ev({ digest: 'sha256:' + '2'.repeat(64), action: 'approved' })], registries: [{ registry: 'ghcr.io', state: 'read' }] });
    const { target, done } = await render({ objects: ['payments'], total: 1, label: 'payments 1.0.0', match: 'payments@1.0.0' });
    expect(audit.calls[0][0]).toEqual(expect.objectContaining({ object: ['payments'], match: 'payments@1.0.0', limit: 5 }));
    expect(target.querySelectorAll('[data-testid="audit-event"]')).toHaveLength(2);
    expect(target.querySelector('#as-h')!.textContent).toContain('2 events about');
    const open = target.querySelector('[data-testid="audit-section-open"]')!.getAttribute('href')!;
    expect(open).toContain('object=payments');
    expect(open).toContain('match=payments%401.0.0');
    expect(target.textContent).toContain('pacto fleet audit --object payments --match payments@1.0.0');
    done();
  });

  it('shows nothing on a host without an Audit log', async () => {
    audit.answer = () => rejectLater(new ApiError(404, 'not found'));
    const { target, done } = await render({ objects: ['payments'], total: 1, label: 'payments' });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="audit-section"]')).toBeNull(), { timeout: 5000 });
    done();
  });

  it('says the events are unknown when the read fails, never none', async () => {
    audit.answer = () => rejectLater(new ApiError(500, 'boom'));
    const { target, done } = await render({ objects: ['payments'], total: 1, label: 'payments' });
    await vi.waitFor(() => expect(target.querySelector('[role="alert"]')?.textContent).toContain('unknown'), { timeout: 5000 });
    expect(target.textContent).not.toContain('No event');
    done();
  });

  it('says an unread registry leaves an empty answer unknown, and names how many children it covers', async () => {
    audit.answer = async () => ({ total: 0, events: [], registries: [{ registry: 'harbor', state: 'unknown' }] });
    const { target, done } = await render({ objects: ['a', 'b'], total: 40, label: 'team-a' });
    expect(target.textContent).toContain('could not be read, so an event there is unknown');
    expect(target.textContent).toContain('its first 2 of 40 services');
    done();
  });
});
