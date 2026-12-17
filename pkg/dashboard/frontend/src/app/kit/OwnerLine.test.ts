// The two-owners warning names each team as a link to its page (flow audit M10), in the same words as before.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import OwnerLine from './OwnerLine.svelte';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });

it('links every team that claims it, and names a non-team claim as written', () => {
  apps.push(mount(OwnerLine, { target: document.body, props: { owner: 'platform', claims: ['platform', 'data', 'alice@example.com'], what: 'this offering' } }));
  flushSync();
  const w = document.body.querySelector('[data-owner-conflict]')!;
  expect(w.textContent).toBe('Three owners say they own this offering: platform, data and alice@example.com. Ask them to agree.');
  expect([...w.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['#/teams/platform', '#/teams/data']);
});
