// What the app receives (cold test 3 B5, C4): it leads with the variables the app gets, renaming is a secondary action that
// really edits (published or not) with no placeholder that reads as a value, the bulk rename is one short line, and a
// certificate on the claimed block says what changes for the app.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ConnectionEnv from './ConnectionEnv.svelte';
import { api } from '../../../lib/api.ts';
import type { Canvas } from './canvas.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const KEYS = ['uri', 'host', 'port', 'dbname', 'user', 'password'].map((k) => ({ key: k, env: k }));
const canvas = (cert = false): Canvas => ({ env: 'prod', scope: 'svc', nodes: [
  { id: 's', kind: 'service', name: 'svc', pub: true },
  { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql', pub: true },
  ...(cert ? [{ id: 'crt', kind: 'offering' as const, name: 'certificate', offering: 'certificate', values: { host: 'postgresql.svc.apps.example.io', issuer: 'internal-ca' } }] : []),
], edges: [
  { id: 'e', kind: 'claim', from: 's', to: 'db', pub: true },
  ...(cert ? [{ id: 'a', kind: 'attach' as const, from: 'crt', to: 'db' }] : []),
] });
async function draw(c: Canvas, onchange = vi.fn(), disabled = false) {
  vi.spyOn(api, 'blockConnection').mockResolvedValue({ keys: KEYS, secret: '{name}-app' } as never);
  app = mount(ConnectionEnv, { target: document.body, props: { c, edge: c.edges[0], offering: 'postgresql', env: 'prod', disabled, onchange } });
  await tick(); await Promise.resolve(); flushSync();
  return onchange;
}

it('B5: leads with what the app gets and renames as a secondary, editable action on a published connection', async () => {
  const on = await draw(canvas());
  expect(document.querySelector('[data-cb-conn-gets]')?.textContent).toBe('Your app gets: uri, host, port, dbname, user, password.');
  const fold = document.querySelector<HTMLDetailsElement>('details[data-cb-rename]')!;
  expect(fold.open).toBe(false);
  const ins = [...document.querySelectorAll<HTMLInputElement>('[data-cb-envmap]')];
  expect(ins.every((i) => !i.disabled && !/POSTGRESQL/.test(i.placeholder))).toBe(true);
  const bulk = document.querySelector<HTMLButtonElement>('[data-cb-envsuggest]')!;
  expect(bulk.textContent).toBe('Use POSTGRESQL_* names');
  bulk.click();
  expect(on).toHaveBeenCalledWith(expect.objectContaining({ uri: 'POSTGRESQL_URI', password: 'POSTGRESQL_PASSWORD' }));
});

it('B5: a person who may not change it sees the names disabled with the reason next to them', async () => {
  await draw(canvas(), vi.fn(), true);
  expect([...document.querySelectorAll<HTMLInputElement>('[data-cb-envmap]')].every((i) => i.disabled)).toBe(true);
  expect(document.querySelector('[data-cb-rename-why]')?.textContent).toMatch(/\S/);
});

it('C4: a certificate on the database says the connection is encrypted, the host to connect to and the issuer to trust', async () => {
  await draw(canvas(true));
  const t = document.querySelector('[data-cb-conn-tls]')?.textContent ?? '';
  expect(t).toMatch(/encrypted/);
  expect(t).toContain('postgresql.svc.apps.example.io');
  expect(t).toContain('internal-ca');
});
