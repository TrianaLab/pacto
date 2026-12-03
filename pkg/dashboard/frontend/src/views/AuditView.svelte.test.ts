/**
 * The Audit log (#600 P31b): completeness per registry, the filters in the URL, Stream and
 * Chain with a dangling referrer drawn as a break, export of exactly the filters, and
 * Verify again on a zoomed event.
 */
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { auditFn, exportFn, verifyFn, saveFn } = vi.hoisted(() => ({ auditFn: vi.fn(), exportFn: vi.fn(), verifyFn: vi.fn(), saveFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { audit: (...a: unknown[]) => auditFn(...a), auditExport: (...a: unknown[]) => exportFn(...a), auditVerify: (...a: unknown[]) => verifyFn(...a) } };
});
vi.mock('../lib/saveFile.ts', () => ({ saveFile: (...a: unknown[]) => saveFn(...a) }));

// @ts-expect-error — Svelte component has no declaration file
import AuditView from './AuditView.svelte';

const d = (c: string) => 'sha256:' + c.repeat(64);
const ev = (o: Record<string, unknown>) => ({ time: '2026-11-20T10:00:00Z', registry: 'ghcr.io', repository: 'acme/payments', kind: 'application/vnd.pacto.bundle.v1+tar', verdict: 'verified', object: 'payments', actor: 'ci', ...o });
const page = {
  total: 4, hidden: 1, asOf: '2026-11-22T09:40:00Z', completeness: 'partial',
  events: [
    ev({ digest: d('4'), subject: d('9'), action: 'approved', actor: 'agent:claude on behalf of ana@acme.io', dangling: true, kind: 'application/vnd.pacto.decision.v1+json', time: '2026-11-21T10:00:00Z' }),
    ev({ digest: d('3'), subject: d('1'), action: 'signed', kind: 'application/vnd.dev.sigstore.bundle.v0.3+json' }),
    ev({ digest: d('2'), action: 'published', tags: ['1.1.0'], verdict: 'invalid', time: '2026-11-19T10:00:00Z' }),
    ev({ digest: d('1'), action: 'published', tags: ['1.0.0'], time: '2026-11-18T10:00:00Z' }),
  ],
  facets: { registries: [{ value: 'ghcr.io', count: 4 }, { value: 'harbor.labs.acme.io', count: 0 }], kinds: [], actions: [{ value: 'published', count: 2 }], actors: [], objects: [], verdicts: [{ value: 'dangling', count: 1 }] },
  buckets: [{ day: '2026-11-20T00:00:00Z', count: 3 }],
  registries: [{ registry: 'ghcr.io', state: 'read', asOf: '2026-11-22T09:40:00Z', events: 4 }, { registry: 'harbor.labs.acme.io', state: 'unknown', reasons: ['refused'], events: 0 }],
};

function render(params: Record<string, string>, capabilities: unknown = { auditLog: true }) {
  const target = document.createElement('div');
  document.body.appendChild(target);
  const c = mount(AuditView, { target, props: { capabilities, params, refreshTick: 0 } });
  return { target, done: () => { unmount(c); target.remove(); } };
}
const q = (t: HTMLElement, id: string) => t.querySelector(`[data-testid="${id}"]`);

beforeEach(() => { auditFn.mockReset(); auditFn.mockResolvedValue(page); exportFn.mockReset(); verifyFn.mockReset(); saveFn.mockReset(); });

describe('AuditView', () => {
  it('says the host serves none without the capability, and reads nothing', () => {
    const { target, done } = render({}, { auditLog: false });
    expect(target.textContent).toContain('This dashboard serves no Audit log');
    expect(auditFn).not.toHaveBeenCalled();
    done();
  });

  it('reads the URL filters and shows completeness, hidden and the stream', async () => {
    const { target, done } = render({ registry: 'ghcr.io', verdict: 'dangling,invalid', range: '7d' });
    await vi.waitFor(() => expect(q(target, 'audit-stream')).not.toBeNull());
    expect(auditFn).toHaveBeenCalledWith(expect.objectContaining({ registry: ['ghcr.io'], verdict: ['dangling', 'invalid'], limit: 50 }));
    expect(q(target, 'audit-registries')!.textContent).toContain('Unknown: not read');
    expect(q(target, 'audit-hidden')!.textContent).toContain('1 event');
    const rows = target.querySelectorAll('[data-testid="audit-event"]');
    expect(rows.length).toBe(4);
    expect(rows[0].textContent).toContain('an agent on behalf of ana@acme.io');
    expect(rows[0].querySelector('b')!.getAttribute('title')).toBe('claude');
    expect(rows[0].textContent).toContain('dangling: the subject is gone');
    expect(target.querySelector('table')).toBeNull();
    done();
  });

  it('shows the code a refused event cites under it', async () => {
    auditFn.mockResolvedValue({ ...page, events: [ev({ digest: d('5'), action: 'refused', code: 'AgentsMayNotApprove', subject: d('1') }), ...page.events] });
    const { target, done } = render({});
    await vi.waitFor(() => expect(q(target, 'audit-event-code')).not.toBeNull());
    expect(target.querySelectorAll('[data-testid="audit-event-code"]')).toHaveLength(1);
    expect(q(target, 'audit-event-code')!.textContent).toBe('AgentsMayNotApprove');
    done();
  });

  it('draws the chain with the dangling referrer as a break and the invalid signature in words', async () => {
    const { target, done } = render({ show: 'chain' });
    await vi.waitFor(() => expect(q(target, 'audit-chain')).not.toBeNull());
    const chain = q(target, 'audit-chain')!;
    expect(chain.textContent).toContain('missing subject');
    expect(chain.textContent).toContain('invalid: the signature does not match the content');
    expect(chain.querySelectorAll('[data-audit-problem]').length).toBe(2);
    done();
  });

  it('pages older history into the chain with Load older, by cursor', async () => {
    auditFn.mockResolvedValueOnce({ ...page, next: 'c1' });
    auditFn.mockResolvedValueOnce({ ...page, events: [ev({ digest: d('0'), action: 'published', tags: ['0.9.0'], time: '2026-11-10T10:00:00Z' })], next: '' });
    const { target, done } = render({ show: 'chain' });
    await vi.waitFor(() => expect(q(target, 'audit-chain-older')).not.toBeNull());
    (q(target, 'audit-chain-older') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(q(target, 'audit-chain')!.textContent).toContain('0.9.0'));
    expect(auditFn).toHaveBeenLastCalledWith(expect.objectContaining({ cursor: 'c1', limit: 500 }));
    expect(q(target, 'audit-chain-older')).toBeNull();
    expect(q(target, 'audit-chain')!.textContent).toContain('loaded so far');
    done();
  });

  it('says Unknown for a registry it could not read, never an empty list', async () => {
    const { target, done } = render({ registry: 'harbor.labs.acme.io' });
    await vi.waitFor(() => expect(q(target, 'audit-unknown')).not.toBeNull());
    expect(q(target, 'audit-export')!.textContent).toContain('Export Unknown');
    done();
  });

  it('exports exactly the filters under a name that says them', async () => {
    exportFn.mockResolvedValue({ text: '{}\n', rows: 4 });
    const { target, done } = render({ action: 'published' });
    await vi.waitFor(() => expect(q(target, 'audit-export-csv')).not.toBeNull());
    expect(q(target, 'audit-export')!.textContent).toContain('Export 4 rows');
    (q(target, 'audit-export-csv') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(saveFn).toHaveBeenCalled());
    expect(exportFn).toHaveBeenCalledWith(expect.objectContaining({ action: ['published'] }), 'csv');
    expect(saveFn.mock.calls[0][0]).toMatch(/^pacto-audit_action-published_.*\.csv$/);
    done();
  });

  it('zooms on one event and verifies it again', async () => {
    verifyFn.mockResolvedValue({ held: false, why: 'the manifest is no longer in ghcr.io/acme/payments', present: false, verdict: 'unknown', asOf: '2026-11-22T09:41:00Z' });
    const { target, done } = render({ focus: d('1') });
    await vi.waitFor(() => expect(q(target, 'audit-zoom')).not.toBeNull());
    expect(q(target, 'audit-zoom')!.textContent).toContain('Referrers on this page');
    (q(target, 'audit-verify') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(q(target, 'audit-verified')).not.toBeNull());
    flushSync();
    expect(verifyFn).toHaveBeenCalledWith({ registry: 'ghcr.io', repository: 'acme/payments', digest: d('1'), verdict: 'verified' });
    expect(q(target, 'audit-verified')!.textContent).toContain('Does not hold');
    done();
  });

  it('steps between the revisions of a chain inside the zoom', async () => {
    const { target, done } = render({ show: 'chain', focus: d('3') });
    await vi.waitFor(() => expect(q(target, 'audit-neighbours')).not.toBeNull());
    const links = [...q(target, 'audit-neighbours')!.querySelectorAll('a')].map((a) => a.textContent!.trim());
    expect(links).toEqual(['↑ 1.0.0', '1.1.0 →']);
    done();
  });

  it('j and k step between the problems of the chain, never while typing', async () => {
    const { target, done } = render({ show: 'chain' });
    await vi.waitFor(() => expect(q(target, 'audit-chain')).not.toBeNull());
    const probs = [...target.querySelectorAll('[data-audit-problem]')];
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j' }));
    expect(document.activeElement).toBe(probs[0]);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'j' }));
    expect(document.activeElement).toBe(probs[1]);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k' }));
    expect(document.activeElement).toBe(probs[0]);
    const input = document.createElement('input');
    target.appendChild(input);
    input.focus();
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'j', bubbles: true }));
    expect(document.activeElement).toBe(input);
    done();
  });

  it('j does nothing in the stream', async () => {
    const { target, done } = render({});
    await vi.waitFor(() => expect(q(target, 'audit-stream')).not.toBeNull());
    const ev = new KeyboardEvent('keydown', { key: 'j', cancelable: true });
    window.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(false);
    done();
  });

  it('saves the applied filters as a named view', async () => {
    localStorage.removeItem('pacto-audit-views');
    const { target, done } = render({ action: 'published', range: 'all' });
    await vi.waitFor(() => expect(q(target, 'audit-save')).not.toBeNull());
    expect(q(target, 'audit-saved')).toBeNull();
    (q(target, 'audit-save') as HTMLButtonElement).click();
    flushSync();
    const chip = q(target, 'audit-saved')!.querySelector('a')!;
    expect(chip.textContent).toBe('published · all time');
    expect(chip.getAttribute('href')).toContain('#/audit');
    expect(target.textContent).toContain('Saved the view "published · all time".');
    done();
  });

  it('stacks the strip by action group and keys each group in words', async () => {
    auditFn.mockResolvedValue({ ...page, buckets: [{ day: new Date().toISOString().slice(0, 10) + 'T00:00:00Z', count: 3, actions: [{ value: 'published', count: 2 }, { value: 'refused', count: 1 }] }] });
    const { target, done } = render({});
    await vi.waitFor(() => expect(q(target, 'audit-strip')).not.toBeNull());
    const strip = q(target, 'audit-strip')!;
    expect(strip.querySelectorAll('rect.t-info').length).toBe(1);
    expect(strip.querySelectorAll('rect.t-err').length).toBe(1);
    expect(strip.textContent).toContain('1 refused');
    expect(strip.textContent).toContain('approved, promoted or provisioned');
    done();
  });

  it('shows a failed read as an error', async () => {
    auditFn.mockRejectedValue(new Error('boom'));
    const { target, done } = render({});
    await vi.waitFor(() => expect(q(target, 'audit-error')).not.toBeNull());
    done();
  });
});
