// cold test 13 C16: a service's logs are read in the dashboard, each pod with its newest lines, with why when unread
import { describe, it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { api } from '../../lib/api.ts';
import LogView from './LogView.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r)); flushSync(); };
const show = async () => { const t = document.createElement('div'); document.body.append(t); apps.push(mount(LogView, { target: t, props: { ns: 'preview-1', svc: 'web' } })); await settle(); return t; };

describe('LogView', () => {
  it('shows each pod with its newest lines, and Read again reads them once more', async () => {
    const read = vi.spyOn(api, 'deliveryLogs').mockResolvedValue({ namespace: 'preview-1', service: 'web', pods: [{ pod: 'web-0', lines: ['one', 'two'] }, { pod: 'web-1', lines: [], why: 'forbidden' }] } as never);
    const t = await show();
    expect(read).toHaveBeenCalledWith('preview-1', 'web');
    expect(t.querySelector('[data-logs-pod=web-0]')!.textContent).toBe('one\ntwo');
    expect(t.textContent).toContain('Pod web-1: Pacto could not read it, forbidden');
    t.querySelector<HTMLButtonElement>('[data-logs-again]')!.click(); await settle();
    expect(read).toHaveBeenCalledTimes(2);
  });
  it('says no pod runs yet, and why when the read fails', async () => {
    vi.spyOn(api, 'deliveryLogs').mockResolvedValue({ namespace: 'preview-1', service: 'web', pods: [] } as never);
    expect((await show()).querySelector('[data-logs-none]')).not.toBeNull();
    apps.splice(0).forEach((a) => unmount(a));
    vi.spyOn(api, 'deliveryLogs').mockRejectedValue(new Error('down'));
    expect((await show()).querySelector('[data-logs-why]')!.textContent).toContain('down');
  });
});

// cold test 15 C11: a temporary environment's logs leave out lines from before it started
describe('sinceLines', () => {
  it('drops lines stamped before the start and keeps unstamped ones', async () => {
    const { sinceLines } = await import('./LogView.svelte');
    const l = ['2026-11-09T11:55:00Z INFO starting', 'a line with no stamp', '2026-11-09T13:04:00Z INFO GET /healthz 200'];
    expect(sinceLines(l, '2026-11-09T13:03:00Z')).toEqual({ lines: [l[1], l[2]], dropped: 1 });
    expect(sinceLines(l, '')).toEqual({ lines: l, dropped: 0 });
  });
  it('says what it left out', async () => {
    vi.spyOn(api, 'deliveryLogs').mockResolvedValue({ pods: [{ pod: 'web-0', lines: ['2026-11-09T11:55:00Z INFO starting', '2026-11-09T11:56:00Z INFO up'] }] } as never);
    const t = document.createElement('div'); document.body.append(t); apps.push(mount(LogView, { target: t, props: { ns: 'preview-1', svc: 'web', since: '2026-11-09T13:03:00Z' } })); await settle();
    // cold test 16 C13: the note never counts, since the newest lines move on every read
    expect(t.textContent).toContain('Pod web-0: nothing written since the environment started. 2 lines from before the environment started are left out');
    expect(t.querySelector('[data-logs-pod]')).toBeNull();
  });
});

// cold test 16 C7: a stamp reads on the reader's clock, as every other time does; a line with no stamp stays
describe('localLine', () => {
  it('writes the stamp as localStamp with seconds', async () => {
    const { localLine } = await import('./LogView.svelte');
    const { localStamp } = await import('./kit.ts');
    expect(localLine('2026-11-09T12:01:07Z INFO up')).toBe(`${localStamp('2026-11-09T12:01:07Z')}:07 INFO up`);
    expect(localLine('no stamp here')).toBe('no stamp here');
    expect(localLine('2026-13-99Tbad x')).toBe('2026-13-99Tbad x');
  });
});
