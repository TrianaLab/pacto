// Audit r3 W03 (RC02): the one permission result decides Create up front (kit/acting may, through Act), from the real
// session. A view-only person gets a disabled Create with who creates and the ask beside it; a person who may build gets
// the three doors.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import CreateMenu from './CreateMenu.svelte';
import { session } from '../../../lib/session.svelte.ts';
import { scope } from '../../kit/scopeState.svelte.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; session.data = null; scope.mine = []; });

it('offers a view-only person no Create, and says who creates and the ask (W03)', () => {
  session.data = { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] } as never;
  session.loaded = true;
  app = mount(CreateMenu, { target: document.body }); flushSync();
  const b = document.querySelector<HTMLButtonElement>('[data-createm]')!;
  expect(b.disabled).toBe(true);
  const why = document.getElementById(b.getAttribute('aria-describedby')!)!;
  expect(why.textContent).toMatch(/view-only access/i);
  expect(why.dataset.actDenied, 'the ask beside it').toBe('access-request');
});

it('opens the three doors for a person who may build', () => {
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
  session.loaded = true;
  scope.mine = [{ label: 'payments', key: 'team:payments' }];
  app = mount(CreateMenu, { target: document.body }); flushSync();
  const b = document.querySelector<HTMLButtonElement>('[data-createm]')!;
  expect(b.disabled).toBe(false);
  b.click(); flushSync();
  expect(document.querySelectorAll('[role=menuitem]').length).toBeGreaterThan(0);
});
