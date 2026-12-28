// R11-16 (RC02): a view-only reader asks nobody: Approvers says who can approve and that it waits on their Home, but offers
// no Ask them link; a reader who may act is offered it
import { it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
const view = vi.hoisted(() => ({ only: false }));
vi.mock('./acting.ts', async (orig) => ({ ...(await orig<typeof import('./acting.ts')>()), isViewOnly: () => view.only }));
vi.mock('../data/approvalRule.ts', async (orig) => ({ ...(await orig<typeof import('../data/approvalRule.ts')>()), approversOf: async () => [{ name: 'Sam', email: 'sam@example.com', id: 'sam' }] }));
vi.mock('../data/attention.svelte.ts', () => ({ waitsInToDecide: async () => true }));
import Approvers from './Approvers.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
it.each([[false, true], [true, false]])('view-only %s offers the Ask them link: %s', async (only, offered) => {
  view.only = only;
  const t = document.createElement('div'); document.body.append(t);
  app = mount(Approvers, { target: t, props: { teams: ['payments'], href: '#/decisions/prod/x', waitKey: 'prod/x' } });
  flushSync();
  await vi.waitFor(() => expect(t.querySelector('[data-ask-waits]')).not.toBeNull());
  expect(!!t.querySelector('[data-ask-them]')).toBe(offered);
});
