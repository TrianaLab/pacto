// R14-13 (RC60): with the engine failing, Settings read "Settings not published yet" and "View only" with no Try again. A
// failed read is named as one (unread), so the page draws the one State with Try again and the chip says unknown.
import { it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { api } from '../../../lib/api.ts';
import { readSettingsDecl } from '../../data/api/arrives.ts';
import SelfBanner from './SelfBanner.svelte';

afterEach(() => { vi.restoreAllMocks(); document.body.innerHTML = ''; });
it('a failed settings read names what it could not read, and the chip says unknown, never not published', async () => {
  vi.spyOn(api, 'blockGet').mockRejectedValue(new Error('engine down'));
  vi.spyOn(api, 'blockList').mockRejectedValue(new Error('engine down'));
  vi.spyOn(api, 'capabilities').mockRejectedValue(new Error('engine down'));
  const d = await readSettingsDecl();
  expect(d.unread).toEqual(['the published settings versions', 'whether you may change settings']);
  const app = mount(SelfBanner, { target: document.body, props: { unread: true } });
  flushSync();
  expect(document.querySelector('#sm-h')!.getAttribute('title')).toContain('Settings version unknown: Pacto could not read it');
  expect(document.querySelector('#sm-h')!.getAttribute('title')).not.toContain('not published yet');
  unmount(app);
});
it('a read that answers is no failure', async () => {
  vi.spyOn(api, 'blockGet').mockResolvedValue({} as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
  vi.spyOn(api, 'capabilities').mockResolvedValue({ settingsWrite: false } as never);
  expect((await readSettingsDecl()).unread).toBeUndefined();
});
