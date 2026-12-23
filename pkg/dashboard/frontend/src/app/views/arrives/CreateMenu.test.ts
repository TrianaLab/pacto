// Audit r3 W03 (RC02): the one permission result decides Create up front. A view-only person gets no Create menu: the
// button is disabled and the sentence beside it says who creates; a person who may build gets the three doors.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
const only = vi.hoisted(() => ({ view: false }));
vi.mock('../../../lib/session.svelte.ts', async (o) => ({ ...(await o<object>()), viewOnly: () => only.view }));
import CreateMenu from './CreateMenu.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('offers a view-only person no Create, and says who creates (W03)', () => {
  only.view = true;
  app = mount(CreateMenu, { target: document.body }); flushSync();
  const b = document.querySelector<HTMLButtonElement>('[data-createm]')!;
  expect(b.disabled).toBe(true);
  expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toMatch(/a person on a team creates/);
});

it('opens the three doors for a person who may build', () => {
  only.view = false;
  app = mount(CreateMenu, { target: document.body }); flushSync();
  expect(document.querySelector<HTMLButtonElement>('[data-createm]')!.disabled).toBe(false);
});

it('the builder reads the same permission result before anything is built (W03)', () => {
  const src = Object.values(import.meta.glob('./ServiceBuilder.svelte', { eager: true, query: '?raw', import: 'default' }) as Record<string, string>)[0];
  expect(src).toMatch(/const can = \$derived\(!actor\(\)\.agent && !viewOnly\(\)\)/);
  expect(src).toMatch(/data-cb-viewonly>\{VIEW_ONLY_WHY\}/);
});
