// cold test 12 m6: the builder's public address of a draft is no link yet, since nothing answers there before delivery
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import PublicAddress from './PublicAddress.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('says where people open it once it is delivered, as text, never a link', () => {
  app = mount(PublicAddress, { target: document.body, props: { lines: [{ env: 'test', host: 'pay.test.apps.example.io' }], gw: 'edge-gateway', onset: () => undefined } });
  flushSync();
  expect(document.querySelector('[data-cb-pubaddr] a')).toBeNull();
  expect(document.querySelector('[data-cb-addr-url]')?.textContent).toBe('https://pay.test.apps.example.io/');
  expect(document.querySelector('.pa-url')?.textContent).toContain('Once it is delivered');
});

it('#706 W3: each address names its gateway and the certificate the gateway serves', () => {
  app = mount(PublicAddress, { target: document.body, props: { lines: [{ env: 'test', host: 'pay.test.apps.example.io' }, { env: 'prod', host: 'pay.apps.example.io' }], gw: 'edge-gateway', facts: { owner: 'platform', envs: ['test', 'prod'], certs: ['wildcard-cert'] }, onset: () => undefined } });
  flushSync();
  expect([...document.querySelectorAll('[data-cb-addr-gw]')].map((x) => x.textContent)).toEqual(['Through edge-gateway, which serves it with wildcard-cert.', 'Through edge-gateway, which serves it with wildcard-cert.']);
});
