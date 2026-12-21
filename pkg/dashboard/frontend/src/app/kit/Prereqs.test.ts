// cold test 15 C1: a prerequisite is drawn as its record: its state, its owning team (a link to the team's page), the
// action that copies the request to send, and the fix Pacto makes itself only where the one host rule accepts it.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import Prereqs from './Prereqs.svelte';
import { prereqsOf, resolvedBy, type PBlock } from '../data/prereq.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

const blocks: PBlock[] = [{ name: 'postgresql', values: {}, on: '' }, { name: 'postgresql-certificate', values: { host: 'postgresql.pay.apps.example.io', issuer: 'internal-ca' }, on: 'postgresql' }];

it('draws the open finding with its team, its request and the fix Pacto can make', async () => {
  const write = vi.fn(async () => {}); Object.assign(navigator, { clipboard: { writeText: write } });
  const ps = prereqsOf(blocks, { svc: 'pay', envs: ['prod'] });
  app = mount(Prereqs, { target: document.body, props: { ps } }); flushSync();
  const li = document.querySelector('[data-code="HostNeedsDnsRecord"]')!;
  expect(li.getAttribute('data-prereq-state')).toBe('open');
  expect(li.textContent).toContain('Open');
  expect(li.querySelector('[data-prereq-team]')?.getAttribute('href')).toBe('#/teams/platform');
  const ask = li.querySelector<HTMLButtonElement>('[data-prereq-request]')!;
  expect(ask.textContent).toBe('Request the DNS record from platform');
  ask.click();
  await vi.waitFor(() => expect(write).toHaveBeenCalledWith(expect.stringContaining('Please add a DNS record for postgresql.pay.apps.example.io that points at postgresql')));
  expect(li.textContent, 'the fix the one host rule accepts').toContain('or use postgresql');
});

it('a resolved finding draws no action', () => {
  const before = prereqsOf(blocks, { svc: 'pay', envs: ['prod'] });
  app = mount(Prereqs, { target: document.body, props: { ps: resolvedBy(before, []) } }); flushSync();
  expect(document.querySelector('[data-prereq-state]')?.getAttribute('data-prereq-state')).toBe('resolved');
  expect(document.querySelector('[data-prereq-request]')).toBeNull();
});
