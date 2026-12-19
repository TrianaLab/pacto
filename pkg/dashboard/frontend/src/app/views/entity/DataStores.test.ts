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
});
