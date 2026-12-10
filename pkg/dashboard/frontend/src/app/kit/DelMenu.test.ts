// One delete lifecycle (frontend-06): the dialog plans through the kernel, publishes the plan reviewed and the page reads
// again at once; a failure that is not an API answer still says what happened.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../Frame.svelte';
import DelMenu from './DelMenu.svelte';
import { ui } from '../ui.svelte.ts';
import { api } from '../../lib/api.ts';
import { forget } from '../data/core.ts';
import { draftSaid } from './vocab.ts';
import { gpDel, offeringDelItems, svcDelItems, removal, cliOf } from './del.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const show = async (items: ReturnType<typeof gpDel>) => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(DelMenu, { target: g, props: { items } }));
  await settle();
  return g;
};

describe('kit DelMenu', () => {
  it('retiring a golden path publishes the plan reviewed and the page reads again without waiting for the poll', async () => {
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'golden-path', intentDigest: 'sha256:i', declarations: 'x', refusals: [] } as never);
    const publish = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/gp:2', draft: false } as never);
    const read = vi.fn(); window.addEventListener('pacto:refresh', read);
    const g = await show(gpDel('go-http', ['a', 'b'], 2, '1.2.0'));
    g.querySelector<HTMLButtonElement>('[data-del="retire-mgp:go-http"]')!.click();
    await settle();
    expect(plan).toHaveBeenCalledWith({ kind: 'golden-path', name: 'go-http', action: 'retire', version: '1.2.0' });
    document.querySelector<HTMLButtonElement>('[data-act-del="retire-mgp:go-http"]')!.click();
    await settle();
    expect(publish).toHaveBeenCalledWith({ kind: 'golden-path', name: 'go-http', action: 'retire', version: '1.2.0', intentDigest: 'sha256:i' });
    expect(read).toHaveBeenCalledTimes(1);
    expect(document.querySelector('[role=dialog] .callout.ok')?.textContent).toContain('Published oci://r/gp:2.');
    window.removeEventListener('pacto:refresh', read);
  });

  it('a draft says where it is recorded, in the one wording every page uses (#600 M15l P16)', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'golden-path', intentDigest: 'sha256:i', declarations: 'x', refusals: [] } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/gp:2', draft: true } as never);
    const g = await show(gpDel('go-http', ['a', 'b'], 2, '1.2.0'));
    g.querySelector<HTMLButtonElement>('[data-del="retire-mgp:go-http"]')!.click();
    await settle();
    document.querySelector<HTMLButtonElement>('[data-act-del="retire-mgp:go-http"]')!.click();
    await settle();
    expect(document.querySelector('[role=dialog]')?.textContent).toContain(draftSaid('oci://r/gp:2'));
  });

  it('a failure that is not an API answer shows its message under the Unknown code', async () => {
    vi.spyOn(api, 'blockPlan').mockRejectedValue(new TypeError('Failed to fetch'));
    const g = await show(offeringDelItems('postgresql', '1.0.0', ['orders']));
    g.querySelector<HTMLButtonElement>('[data-del="offering:postgresql"]')!.click();
    await settle();
    expect(document.querySelector('[role=dialog] [role=alert]')?.textContent).toBe('Unknown Failed to fetch');
    expect(document.querySelector('[data-act-del]')).toBeNull();
  });

  it('the builders plan the kernel change pacto block plan takes', () => {
    expect(removal('cluster member', 'eu-1', 'Delete')).toEqual({ kind: 'cluster-member', name: 'eu-1', action: 'delete' });
    expect(cliOf(gpDel('gp', [], 0, '2.0.0')[0].change!)).toBe('pacto block plan golden-path/gp --action retire --version 2.0.0');
    expect(svcDelItems('orders', '1.0.0', 1, [{ offering: 'pg', dep: 'db' }], '2026-12-08').map((i) => i.change)).toEqual([
      { kind: 'service', name: 'orders', action: 'retire', version: '1.0.0' },
      { kind: 'service', name: 'orders', edit: { 'service.lifecycle.deprecated': '2026-12-08' } },
      { kind: 'service', name: 'orders', edit: { 'dependencies.db': null } },
    ]);
  });
});
