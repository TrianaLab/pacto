// minor 5 (cold test 11): a store named like its offering never shows two links with one name to two places
import { describe, it, expect, vi, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

vi.mock('../../data/api/databox.ts', () => ({
  boxHref: (s: string, n: string) => `#/services/${s}/data/${n}`,
  storesOf: async () => [{ name: 'postgresql', offering: 'postgresql', status: 'no backup', tone: 'wait', backed: false }],
}));
const { default: DataStores } = await import('./DataStores.svelte');

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });

describe('DataStores', () => {
  it('names the box by its name and its offering as the offering', async () => {
    const t = document.createElement('div'); document.body.append(t);
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', add: true } }));
    for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r));
    flushSync();
    const links = [...t.querySelectorAll('[data-svc-box] a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toEqual([['postgresql', '#/services/pw/data/postgresql'], ['the postgresql offering', '#/offerings/postgresql']]);
    expect(t.querySelector('[data-svc-data-add]')!.className).toBe('linkb'); // one style with Uses' Add resource, a link: actions live in the rail
  });
  it('cold test 12 C7: one status per environment, each with its own mark, a Ready one checked', () => {
    const t = document.createElement('div'); document.body.append(t);
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', given: [{ name: 'postgresql', offering: 'postgresql', status: 'Ready', tone: 'ok', backed: true,
      envs: [{ env: 'test', status: 'Ready · backed up 2026-12-14 13:02', tone: 'ok' }, { env: 'prod', status: 'Creating', tone: 'wait' }] }] } }));
    flushSync();
    const rows = [...t.querySelectorAll('[data-svc-box-env]')].map((e) => [e.getAttribute('data-svc-box-env'), e.textContent!.trim()]);
    expect(rows).toEqual([['test', '✓ test: Ready · backed up 2026-12-14 13:02'], ['prod', '○ prod: Creating']]);
  });
  it('cold test 13 B6: reads the stores the page sorted, saying while it reads and when it could not', () => {
    const t = document.createElement('div'); document.body.append(t);
    const a = mount(DataStores, { target: t, props: { svc: 'pw', given: null } }); apps.push(a);
    flushSync();
    expect(t.querySelector('[role=status]')!.textContent).toBe('Reading what pw stores…');
    unmount(a); apps.pop();
    apps.push(mount(DataStores, { target: t, props: { svc: 'pw', given: 'unread' } }));
    flushSync();
    expect(t.querySelector('[data-svc-data-unread]')).not.toBeNull();
  });
});
