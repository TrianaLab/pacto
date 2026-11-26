// ConfirmAction (#600 Decision 14): plan and impact, then ten seconds to undo before
// anything leaves, then a signed receipt that says it cannot be undone.
import { describe, it, expect, afterEach, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import ConfirmAction from './ConfirmAction.svelte';
import { hold, ACTION_SPECS } from '../lib/actions';

let app: ReturnType<typeof mount> | null = null;
beforeEach(() => { vi.useFakeTimers(); });
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; vi.useRealTimers(); });

function render(props: Record<string, unknown>) {
  const opener = document.createElement('button');
  opener.textContent = 'Approve';
  document.body.append(opener);
  opener.focus();
  app = mount(ConfirmAction, { target: document.body, props: { open: true, kind: 'approve', ...props } as never });
  flushSync();
  return { d: document.querySelector('[data-testid="confirm-action"]') as HTMLDialogElement, opener };
}
const q = (s: string) => document.querySelector(s) as HTMLElement;

describe('ConfirmAction', () => {
  it('shows the outcome, the plan, the impact and why, with Confirm under them', () => {
    const { d } = render({ plan: ['payments-api 1.4.0 goes to production'], impact: '2 services may break.', why: 'You are in team payments.', send: vi.fn() });
    expect(d.querySelector('h2')?.textContent).toBe('Approve this change');
    expect(q('[data-testid="confirm-plan"]').textContent).toContain('payments-api 1.4.0');
    expect(q('[data-testid="confirm-impact"]').textContent).toBe('2 services may break.');
    expect(q('[data-testid="confirm-why"]').textContent).toBe('You are in team payments.');
    expect(q('[data-testid="confirm-go"]').textContent).toBe('Approve');
  });

  it('holds the request ten seconds and Undo cancels it before anything is sent', async () => {
    const send = vi.fn().mockResolvedValue({});
    render({ send });
    q('[data-testid="confirm-go"]').click();
    flushSync();
    expect(q('[data-testid="confirm-hold"]').textContent).toBe('Sending in 10 s');
    vi.advanceTimersByTime(3000);
    flushSync();
    expect(q('[data-testid="confirm-hold"]').textContent).toBe('Sending in 7 s');
    q('[data-testid="confirm-undo"]').click();
    flushSync();
    vi.advanceTimersByTime(20_000);
    expect(send).not.toHaveBeenCalled();
    expect(q('[data-testid="confirm-undone"]').textContent).toBe('Nothing was sent.');
  });

  it('sends once the window ends and ends on a signed receipt that cannot be undone', async () => {
    const send = vi.fn().mockResolvedValue({ identity: 'ana@example.com', record: 'op-413', recordHref: '#/delivery/changes/ns/op-413' });
    const onDone = vi.fn();
    render({ send, onDone });
    q('[data-testid="confirm-go"]').click();
    flushSync();
    vi.advanceTimersByTime(9000);
    expect(send).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1000);
    expect(send).toHaveBeenCalledTimes(1);
    await Promise.resolve(); await tick(); flushSync();
    const r = q('[data-testid="confirm-receipt"]');
    expect(r.textContent?.replace(/\s+/g, ' ').trim()).toBe('Signed as ana@example.com · cannot undo · op-413');
    expect(r.querySelector('a')?.getAttribute('href')).toBe('#/delivery/changes/ns/op-413');
    expect(onDone).toHaveBeenCalled();
  });

  it('an unsigned action says what happened instead', async () => {
    render({ kind: 'apply', send: vi.fn().mockResolvedValue({ message: 'The plan is proposed.' }) });
    q('[data-testid="confirm-go"]').click();
    flushSync();
    vi.advanceTimersByTime(10_000);
    await Promise.resolve(); await tick(); flushSync();
    expect(q('[data-testid="confirm-receipt"]').textContent?.trim()).toBe('The plan is proposed.');
  });

  it('shows the refusal when the server refuses', async () => {
    render({ send: vi.fn().mockRejectedValue(Object.assign(new Error('no rights'), { status: 403 })) });
    q('[data-testid="confirm-go"]').click();
    flushSync();
    vi.advanceTimersByTime(10_000);
    await Promise.resolve(); await tick(); flushSync();
    expect(q('[data-testid="confirm-action"]').getAttribute('data-stage')).toBe('failed');
    expect(q('[data-testid="confirm-action"]').textContent).toContain('no rights');
  });

  it('gives focus back to the opener when it closes', () => {
    const onClose = vi.fn();
    const { d, opener } = render({ send: vi.fn(), onClose });
    d.dispatchEvent(new Event('close'));
    expect(onClose).toHaveBeenCalled();
    expect(document.activeElement).toBe(opener);
  });

  it('names a signed record for every kind but apply', () => {
    expect(Object.entries(ACTION_SPECS).filter(([, s]) => !s.signed).map(([k]) => k)).toEqual(['apply']);
  });
});

describe('hold', () => {
  it('ticks down whole seconds and sends at the end', () => {
    const ticks: number[] = [];
    const send = vi.fn();
    hold(send, (s) => ticks.push(s), 3000);
    vi.advanceTimersByTime(3000);
    expect(ticks).toEqual([3, 2, 1]);
    expect(send).toHaveBeenCalledTimes(1);
  });
});
