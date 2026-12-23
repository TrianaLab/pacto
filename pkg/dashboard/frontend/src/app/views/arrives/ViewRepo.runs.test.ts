// R5-23 (RC40, dashboard: no tables by default): a repository's runs are drawn first, one mark per run that names itself,
// and the rows are behind Show as a list
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ViewRepo from './ViewRepo.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('draws the runs as marks and keeps the list behind a toggle', async () => {
  const repo = { entity: { key: 'repo:github.com/o/orders-service' }, meta: { asOf: '2026-11-09T13:15:00Z' }, repository: {
    facts: { caller: 'workflow', plan: { state: 'clear' } }, owners: [{ label: 'commerce' }], services: [{ label: 'orders-service' }], servicesTotal: 1, badges: [],
    runs: [{ kind: 'impact', service: 'orders-service', ref: 'refs/heads/main', state: 'clear', at: '2026-10-31T13:00:00Z' }],
    publishes: [{ service: 'orders-service', version: '1.2.1', revision: { label: '1.2.1' }, signature: { verified: true }, at: '2026-10-30T10:00:00Z' }] } };
  app = mount(ViewRepo, { target: document.body, props: { path: 'github.com/o/orders-service', repo: repo as never } });
  flushSync(); await tick();
  const marks = [...document.querySelectorAll('[data-run-strip] a')];
  expect(marks).toHaveLength(2);
  expect(marks.every((a) => (a.getAttribute('aria-label') ?? '').includes('orders-service'))).toBe(true);
  const list = document.querySelector<HTMLDetailsElement>('[data-run-list]')!;
  expect(list.open, 'the rows wait behind Show as a list').toBe(false);
  expect(list.querySelector('summary')!.textContent).toBe('Show as a list');
});
