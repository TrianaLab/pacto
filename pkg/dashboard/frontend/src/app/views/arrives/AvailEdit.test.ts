// Where an offering is available (#600 M15l D10): one chip per environment, toggled in the shared platform map draft the
// Build map edits; an environment whose offerings are unknown cannot be changed, so nothing Pacto could not see drops.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import AvailEdit from './AvailEdit.svelte';
import { edLoad, availIn } from '../../data/api/arrives.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; sessionStorage.clear(); });
const map = { rungs: [{ id: 'staging', name: 'staging' }, { id: 'prod', name: 'prod' }], ladders: [], gates: [], asOf: '', completeness: 'complete', avail: { staging: ['redis'] } } as never;

it('adds the offering to an environment in the shared draft, and leaves an unknown environment alone', () => {
  sessionStorage.clear();
  app = mount(AvailEdit, { target: document.body, props: { name: 'postgresql', map, cat: null } });
  flushSync();
  const st = document.querySelector<HTMLButtonElement>('[data-avail-on="staging"]')!, pr = document.querySelector<HTMLButtonElement>('[data-avail-on="prod"]')!;
  expect(st.getAttribute('aria-pressed')).toBe('false');
  expect(pr.disabled).toBe(true);
  st.click(); flushSync();
  expect(st.getAttribute('aria-pressed')).toBe('true');
  // the Build map reads the same draft, and Build > Environments reviews and publishes it
  expect(edLoad(map).avail).toEqual({ staging: ['redis', 'postgresql'] });
  expect(document.querySelector('[data-avail-review]')?.getAttribute('href')).toBe('#/build/environments?step=3');
  st.click(); flushSync();
  expect(edLoad(map).avail).toEqual({ staging: ['redis'] });
});

it('reads an environment the platform map does not list from the catalog facts, as the Build map does (#600 M15p)', () => {
  sessionStorage.clear();
  const cat = { offTotal: 2, offerings: [{ n: 'redis', key: 'redis', prov: 'declared', envs: ['prod'], envsPartial: false }, { n: 'postgresql', key: 'postgresql', prov: 'declared', envs: [], envsPartial: false }] } as never;
  app = mount(AvailEdit, { target: document.body, props: { name: 'postgresql', map, cat } });
  flushSync();
  const pr = document.querySelector<HTMLButtonElement>('[data-avail-on="prod"]')!;
  expect(pr.disabled).toBe(false);
  pr.click(); flushSync();
  expect(edLoad(map).avail).toEqual({ prod: ['redis', 'postgresql'] });
  expect(availIn(null, map, { offTotal: 3, offerings: [] } as never, { id: 'prod', name: 'prod' })).toBeNull();
});
