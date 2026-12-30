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
// R15-fields: what the server answers (pkg/prereq Example and TLSOf on GET /api/block/connection): the panel draws it as served
const EX: Record<string, string> = { uri: 'postgresql://app:<password>@postgresql:5432/postgresql', host: 'postgresql', port: '5432', dbname: 'postgresql', user: 'app', password: '<generated, hidden>' };
const KEYS = Object.keys(EX).map((k) => ({ key: k, env: k, example: EX[k] }));
const MOUNT = '/etc/tls/certificate/ca.crt';
const TLS = { cert: 'certificate', host: 'postgresql.svc.apps.example.io', mount: MOUNT, prefix: 'POSTGRESQL_', variables: [{ name: 'POSTGRESQL_SSLROOTCERT', value: MOUNT }, { name: 'POSTGRESQL_TLS_URI', value: `postgresql://app@postgresql.svc.apps.example.io:5432/postgresql?sslmode=verify-full&sslrootcert=${MOUNT}` }] };
const canvas = (cert = false): Canvas => ({ env: 'prod', scope: 'svc', nodes: [
  { id: 's', kind: 'service', name: 'svc', pub: true },
  { id: 'db', kind: 'offering', name: 'postgresql', offering: 'postgresql', pub: true },
  ...(cert ? [{ id: 'crt', kind: 'offering' as const, name: 'certificate', offering: 'certificate', values: { host: 'postgresql.svc.apps.example.io', issuer: 'internal-ca' } }] : []),
], edges: [
  { id: 'e', kind: 'claim', from: 's', to: 'db', pub: true },
  ...(cert ? [{ id: 'a', kind: 'attach' as const, from: 'crt', to: 'db' }] : []),
] });
async function draw(c: Canvas, onchange = vi.fn(), disabled = false, envs: string[] = [], dnsHosts: string[] = ['postgresql.svc.apps.example.io']) {
  vi.spyOn(api, 'blockConnection').mockImplementation(async (_o, _e, _c, certs = []) => ({ keys: KEYS, secret: '{name}-app', ...(certs.length ? { tls: certs.map((x) => ({ ...TLS, cert: x.split(':')[0], host: x.split(':')[1] })) } : {}) }) as never);
  app = mount(ConnectionEnv, { target: document.body, props: { c, edge: c.edges[0], offering: 'postgresql', env: 'prod', envs, disabled, dnsHosts, onchange } });
  await tick(); await Promise.resolve(); flushSync();
  return onchange;
}

it('B5: leads with what the app gets and renames as a secondary, editable action on a published connection', async () => {
  const on = await draw(canvas());
  expect(document.querySelector('[data-cb-conn-gets]')?.textContent).toBe('Your app reads the environment variables below, named exactly as the container sees them.');
  const fold = document.querySelector<HTMLDetailsElement>('details[data-cb-rename]')!;
  expect(fold.open).toBe(false);
  const ins = [...document.querySelectorAll<HTMLInputElement>('[data-cb-envmap]')];
  expect(ins.every((i) => !i.disabled && !/POSTGRESQL/.test(i.placeholder))).toBe(true);
  // R15-fields: the names are the server's (delivery.EnvName): the panel builds none and offers no rename of its own
  expect(document.querySelector('[data-cb-envsuggest]')).toBeNull();
  expect(on).not.toHaveBeenCalled();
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

it('r4 C4: names each variable in code with one example value', async () => {
  await draw(canvas());
  const li = [...document.querySelectorAll('[data-cb-conn-vars] li')].map((x) => x.textContent);
  // cold test 8 C5: the variable as the process reads it, its full example and the Secret key it comes from
  // cold test 11 C3: NAME=example, exactly as the container sees it
  expect(li).toEqual(['uri=postgresql://app:<password>@postgresql:5432/postgresqlfrom the Secret key uri', 'host=postgresqlfrom the Secret key host', 'port=5432from the Secret key port',
    'dbname=postgresqlfrom the Secret key dbname', 'user=appfrom the Secret key user', 'password=<generated, hidden>from the Secret key password']);
  expect(document.querySelector('[data-cb-conn-vars] code')?.textContent).toBe('uri=postgresql://app:<password>@postgresql:5432/postgresql');
});

it('r4 C4: a certificate lists what changes for the app: the host, the CA file and the client setting', async () => {
  await draw(canvas(true));
  const t = document.querySelector('[data-cb-conn-tls]')?.textContent ?? '';
  expect(t).toContain('ca.crt');
  await vi.waitFor(() => expect(document.querySelector('[data-cb-tls-secret]')?.textContent).toMatch(/-certificate-\S*-tls$/));
  expect(t).toContain('sslmode=verify-full');
});

it('cold test 8 C6: a certificate splits what Pacto does from what you change in the workload, from this connection\'s values', async () => {
  await draw(canvas(true));
  const t = document.querySelector('[data-cb-conn-tls]')!;
  expect(t.querySelector('[data-cb-tls-pacto]')?.textContent).toBe('Pacto delivers');
  expect(t.querySelector('[data-cb-tls-you]')?.textContent).toBe('You change');
  // cold test 12 C2: the connection gains its TLS variables and the workload change is a snippet to copy, mount included
  expect(t.textContent).toContain('POSTGRESQL_TLS_URI=postgresql://app@postgresql.svc.apps.example.io:5432/postgresql?sslmode=verify-full&sslrootcert=/etc/tls/certificate/ca.crt');
  expect(t.textContent).toContain('POSTGRESQL_SSLROOTCERT=/etc/tls/certificate/ca.crt');
  // named after its claim as the promoter names it (resourceName), never after the bare block
  await vi.waitFor(() => expect(t.querySelector('[data-cb-tls-snippet]')?.textContent).toMatch(/secretName: \S+-certificate-\S+-tls/));
  const snip = t.querySelector('[data-cb-tls-snippet]')?.textContent ?? '';
  expect(snip).toContain('mountPath: /etc/tls/certificate');
  expect(t.querySelector('[data-cb-tls-copy]')).not.toBeNull();
  // cold test 12 C3: it says where the host resolves
  expect(t.querySelector('[data-cb-tls-dns]')?.textContent).toContain('Pacto creates no DNS record for postgresql.svc.apps.example.io: until your platform team adds one');
});

it('cold test 16 B1: one snippet per environment, each with the literal Secret What the app receives names for it', async () => {
  await draw(canvas(true), vi.fn(), false, ['test', 'prod']);
  const t = document.querySelector('[data-cb-conn-tls]')!;
  await vi.waitFor(() => expect(t.querySelectorAll('[data-cb-tls-env]').length).toBe(2));
  // it opens on the environment the panel shows, with the same Secret name its Pacto delivers line gives
  const sec = t.querySelector('[data-cb-tls-secret]')?.textContent ?? '';
  expect(sec).toMatch(/-prod-\S*tls$/);
  const pre = () => t.querySelector<HTMLElement>('[data-cb-tls-snippet]')!;
  expect(pre().dataset.cbTlsSnippet).toBe('prod');
  expect(pre().textContent).toContain(`secretName: ${sec}`);
  expect(t.textContent).not.toContain('$(');
  t.querySelector<HTMLButtonElement>('[data-cb-tls-env="test"]')!.click();
  flushSync();
  expect(pre().dataset.cbTlsSnippet).toBe('test');
  expect(pre().textContent).toMatch(/secretName: \S+-test-\S*tls/);
  expect(t.querySelector('[data-cb-tls-copy]')?.textContent).toBe('Copy the snippet for test');
});

it('cold test 11 C3, R15-fields: a new connection reads its keys under the names the server gives them; the panel writes none', async () => {
  const c = canvas();
  c.edges[0].pub = false;
  expect(await draw(c)).not.toHaveBeenCalled();
});

it('R15-fields: the TLS record is asked as name:host and drawn as served, its variables and its mount', async () => {
  await draw(canvas(true));
  expect(vi.mocked(api.blockConnection)).toHaveBeenLastCalledWith('postgresql', 'prod', { service: 'svc', configuration: 'postgresql' }, ['certificate:postgresql.svc.apps.example.io']);
  const t = document.querySelector('[data-cb-conn-tls]')!;
  expect([...t.querySelectorAll('[aria-label="TLS variables you add"] li')].map((x) => x.textContent)).toEqual(TLS.variables.map((v) => `${v.name}=${v.value}`));
  expect(t.querySelector('[data-cb-tls-vars]')?.textContent).toContain(MOUNT);
});

it('cold test 14 C1: with a certificate on, the plain address is marked replaced and the panel says which variable to switch to', async () => {
  await draw(canvas(true));
  const uri = document.querySelector('[data-cb-conn-vars] li[data-cb-var-replaced]');
  expect(uri?.getAttribute('data-cb-var-replaced')).toBe('POSTGRESQL_TLS_URI');
  expect(uri?.textContent).toContain('your app switches to POSTGRESQL_TLS_URI: see You change');
  // cold test 15 C4: the heading counts every variable drawn, split by who sets it
  expect(document.querySelector('[data-cb-conn-gets]')?.textContent).toBe('Your app reads the environment variables below, named exactly as the container sees them: Pacto delivers some and you add the rest.');
  expect(document.querySelector('[data-cb-tls-switch]')?.textContent).toBe('Switch your app from uri to POSTGRESQL_TLS_URI: the plain variable connects without TLS.');
  // a public host needs DNS, so the panel never promises encryption on publish alone
  expect(document.querySelector('[data-cb-conn-tls]')?.textContent).not.toContain('Once you publish');
});
it('R12-16: the panel never says the connection is encrypted on delivery alone while the app still connects without TLS', async () => {
  await draw(canvas(true));
  const t = document.querySelector('[data-cb-conn-tls] p')?.textContent ?? '';
  expect(t).toContain('your app reads the TLS variables under You change; until then it connects without TLS');
  expect(t).not.toMatch(/Once you deliver, the connection is encrypted\./);
});

it('cold test 14 B3, R15-fields: the DNS sentence is the server\'s answer: a host no served finding names asks for no record', async () => {
  const c = canvas(true);
  const crt = c.nodes.find((n) => n.values?.host)!;
  crt.values = { ...crt.values, host: 'postgresql' };
  await draw(c, vi.fn(), false, [], []);
  expect(document.querySelector('[data-cb-tls-dns]')?.textContent).toBe('The host is the name the certificate is valid for.');
  expect(document.querySelector('[data-cb-conn-tls]')?.textContent).not.toContain('its DNS record exists');
});

it('#706 W3: with no keys of its adapter here, it lists the keys the interface declares and never asks the owner', async () => {
  vi.spyOn(api, 'blockConnection').mockResolvedValue({ keys: [], secret: '', none: 'its producers.yaml declares keys but no outputs.secret they land in', declared: ['host', 'port', 'user', 'password'] } as never);
  const c = canvas();
  app = mount(ConnectionEnv, { target: document.body, props: { c, edge: c.edges[0], offering: 'postgresql', env: 'prod', onchange: vi.fn() } });
  await tick(); await Promise.resolve(); flushSync();
  expect([...document.querySelectorAll('[aria-label="Keys the interface declares"] code')].map((x) => x.textContent)).toEqual(['host', 'port', 'user', 'password']);
  expect(document.body.textContent).not.toMatch(/ask (the|its) owner/i);
  unmount(app); document.body.innerHTML = '';
  vi.spyOn(api, 'blockConnection').mockResolvedValue({ keys: [], secret: '', none: 'its producers.yaml declares no outputs' } as never);
  app = mount(ConnectionEnv, { target: document.body, props: { c, edge: c.edges[0], offering: 'redis', env: 'prod', onchange: vi.fn() } });
  await tick(); await Promise.resolve(); flushSync();
  expect(document.querySelector('[data-cb-conn-none]')?.textContent).toBe('redis passes nothing to the app: no address, user name or password arrives in its environment variables.');
});
