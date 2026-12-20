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
