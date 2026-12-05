// A saved Audit log view renames in place, refuses a name another view holds, and removes (#600 M13c2).
import { it, expect, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import AudSaved from './AudSaved.svelte';

it('renames and removes a saved view', () => {
  const onrename = vi.fn(), onremove = vi.fn();
  const app = mount(AudSaved, { target: document.body, props: { views: [{ n: 'promoted', h: '#/audit?act=promoted' }, { n: 'agents', h: '#/audit?actor=agent' }], onrename, onremove } });
  const q = <T extends Element>(s: string) => document.body.querySelector<T>(s)!;
  q<HTMLButtonElement>('[data-savedren="promoted"]').click(); flushSync();
  const input = q<HTMLInputElement>('input[aria-label="Rename the saved view promoted"]');
  input.value = 'agents'; input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); flushSync();
  expect(q('[role=alert]').textContent).toContain('already a saved view');
  expect(onrename).not.toHaveBeenCalled();
  input.value = 'prod promotions'; input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })); flushSync();
  expect(onrename).toHaveBeenCalledWith('promoted', 'prod promotions');
  q<HTMLButtonElement>('[data-savedrm="agents"]').click();
  expect(onremove).toHaveBeenCalledWith('agents');
  unmount(app);
});
