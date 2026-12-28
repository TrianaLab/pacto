// cold test 15 C1: a prerequisite is drawn as its record: its state, its owning team (a link to the team's page), the
// action that copies the request to send, and the fix Pacto makes itself, as the server answered them.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Prereqs from './Prereqs.svelte';
import { prereqOf } from '../data/prereq.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

// what GET /api/fleet/prerequisites answers for pay (pkg/prereq): the dashboard draws it as served
const ps = [prereqOf({ id: 'HostNeedsDnsRecord:postgresql-certificate::postgresql.pay.apps.example.io', code: 'HostNeedsDnsRecord', block: 'postgresql-certificate', host: 'postgresql.pay.apps.example.io',
  text: 'postgresql-certificate is valid for postgresql.pay.apps.example.io, and Pacto creates no DNS record for it.', fix: 'Request the DNS record from platform (deliver once it exists), or use postgresql.',
  solved: 'x', short: 'no DNS record', team: 'platform', teamKind: 'team', who: 'team platform', action: 'Request the DNS record from platform',
  request: 'Please add a DNS record for postgresql.pay.apps.example.io that points at postgresql, the block of pay in prod.', use: { block: 'postgresql-certificate', host: 'postgresql' } })];

it('draws the open finding with its team, its request and the fix Pacto can make', async () => {
  const write = vi.fn(async () => {}); Object.assign(navigator, { clipboard: { writeText: write } });
  app = mount(Prereqs, { target: document.body, props: { ps } }); flushSync();
  const li = document.querySelector('[data-code="HostNeedsDnsRecord"]')!;
  expect(li.getAttribute('data-prereq-state')).toBe('open');
  expect(li.textContent).toContain('Open');
  expect(li.querySelector('[data-prereq-team]')?.getAttribute('href')).toBe('#/teams/platform');
  const ask = li.querySelector<HTMLButtonElement>('[data-prereq-request]')!;
  expect(ask.textContent).toBe('Request the DNS record from platform');
  ask.click();
  await vi.waitFor(() => expect(write).toHaveBeenCalledWith(expect.stringContaining('Please add a DNS record for postgresql.pay.apps.example.io that points at postgresql')));
  expect(li.textContent, 'the fix the server\'s host rule accepts').toContain('or use postgresql');
});

it('a resolved finding draws no action', () => {
  app = mount(Prereqs, { target: document.body, props: { ps: ps.map((p) => ({ ...p, state: 'resolved' as const })) } }); flushSync();
  expect(document.querySelector('[data-prereq-state]')?.getAttribute('data-prereq-state')).toBe('resolved');
  expect(document.querySelector('[data-prereq-request]')).toBeNull();
});
