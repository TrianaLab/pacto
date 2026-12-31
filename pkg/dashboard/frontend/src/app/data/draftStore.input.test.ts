// R12-06 (RC46), the one draft rule at the store: a draft exists only after a person's input. Whatever page opens and
// whichever of its effects saves (a declare link redirected to the builder, a wizard step's address, a door's start), the
// store creates no record until an input event reached the page since its address last changed; an existing record is
// updated or cleared whatever moves it. Every draft write passes through draftStore (draftStore.test.ts fails a file that
// keeps a draft elsewhere), so no route can create one on load.
import { it, expect, afterEach, beforeEach } from 'vitest';
import * as store from './draftStore.ts';
import { saveCanvas, loadCanvas, type Canvas } from '../views/arrives/canvas.ts';
import { localAt, pendingAt } from './builder/drafts.ts';

const keys = () => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:'));
const free = (on: boolean) => { (globalThis as { __pactoDraftsFree?: boolean }).__pactoDraftsFree = on; };
const navigate = () => window.dispatchEvent(new HashChangeEvent('hashchange'));
beforeEach(() => { free(false); navigate(); });
afterEach(() => { free(true); });

it('a save or a replace on load creates nothing; after an input it does', () => {
  store.save('wizard', 'offer', { name: 'pg' }, { base: { rev: '' }, source: 'new', blank: { name: '' } });
  const map = 'platform-map', kind = map; // the platform map's one draft: its kind and its name are both platform-map
  store.replace(kind, map, { rev: 'r1', value: { a: 1 }, base: { a: 0 }, asked: null, source: '' });
  expect(keys(), 'no input since the address changed: no draft').toEqual([]);
  document.body.dispatchEvent(new Event('input', { bubbles: true }));
  store.save('wizard', 'offer', { name: 'pg' }, { base: { rev: '' }, source: 'new', blank: { name: '' } });
  expect(keys()).toHaveLength(1);
  // a new address starts again: the record that exists is still updated, a new one is not created
  navigate();
  store.save('wizard', 'offer', { name: 'pg-2' }, { base: { rev: '' }, source: 'new', blank: { name: '' } });
  expect((store.read('wizard', 'offer', 'new')?.value as { name: string }).name).toBe('pg-2');
  store.save('wizard', 'golden-path', { name: 'x' }, { base: { rev: '' }, source: 'new', blank: { name: '' } });
  expect(keys()).toHaveLength(1);
});

const drawing = (scope: string, by = ''): Canvas => ({ id: 'cvmw98bt2dh', env: 'dev', scope, by, nodes: [{ id: 'n1', kind: 'service', name: scope || 'orders', x: 0, y: 0 } as never], edges: [] });
it('a canvas is filed under the service it edits, never its canvas id, and a drawing back at its base is no draft', () => {
  free(true);
  saveCanvas(drawing('payments-webhooks', 'ann'));
  expect(keys().some((k) => k.includes('cvmw98bt2dh')), 'no key names the canvas id').toBe(false);
  expect(keys().some((k) => k.includes(JSON.stringify(['canvas', 'payments-webhooks|ann']).slice(0, -1)))).toBe(true);
  expect(loadCanvas('dev', 'payments-webhooks', 'ann').nodes).toHaveLength(1);
  // undo back to what is published (every node published) removes the record
  saveCanvas({ ...drawing('payments-webhooks', 'ann'), nodes: [{ id: 'n1', kind: 'service', name: 'payments-webhooks', pub: true, x: 0, y: 0 } as never] });
  expect(keys()).toEqual([]);
});

it('every listed draft names its object in words and links to its home; a record an older page filed under a canvas id with no service is listed nowhere', () => {
  free(true);
  saveCanvas(drawing('payments-webhooks', 'ann'));
  // a record an older page filed under the canvas id, drawing no service: never listed, never "Your changes to cv…"
  store.replace('canvas', 'cvold123', { rev: '', value: { id: 'cvold123', env: 'dev', scope: '', by: 'ann', nodes: [], edges: [] }, base: null, asked: null, source: '' });
  const rows = localAt({ build: true }, 'ann').concat(localAt({ kind: 'service', name: 'payments-webhooks' }, 'ann'));
  expect(rows.length).toBeGreaterThan(0);
  for (const r of rows) {
    expect(r.title, 'a human title').not.toMatch(/\bcv[a-z0-9]{6,}\b/);
    expect(r.href, 'a link home').toMatch(/^#\//);
    expect(r.href).not.toMatch(/cv[a-z0-9]{6,}/);
  }
  const at = pendingAt({ drafts: [] } as never, { kind: 'service', name: 'payments-webhooks' }, localAt({ kind: 'service', name: 'payments-webhooks' }, 'ann'), 'ann')!;
  for (const e of at.elsewhere) expect(e.title).not.toMatch(/\bcv[a-z0-9]{6,}\b/);
});

import { mount, unmount, flushSync, tick } from 'svelte';
import { vi } from 'vitest';
import PendingDrafts from '../kit/PendingDrafts.svelte';
import { api } from '../../lib/api.ts';
import { session } from '../../lib/session.svelte.ts';
it('Pending drafts heads only the proposals it counts: an unsent draft is listed under its own heading, never under "Pending drafts 0"', async () => {
  free(true);
  session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'ann', groups: ['team-payments'] } as never;
  vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [] } as never);
  saveCanvas({ ...drawing('payments-webhooks', 'ann'), nodes: [{ id: 'n1', kind: 'service', name: 'payments-webhooks', pub: true, changed: true, x: 0, y: 0 } as never] });
  const g = document.body.appendChild(document.createElement('div'));
  const app = mount(PendingDrafts, { target: g, props: { kind: 'service', name: 'payments-webhooks' } });
  for (let i = 0; i < 6; i++) { await tick(); await new Promise((r) => setTimeout(r)); } flushSync();
  expect(g.querySelector('[data-pd-local-h]')?.textContent).toBe('Your changes, not sent yet');
  expect(g.querySelectorAll('[data-draft-local]')).toHaveLength(1);
  expect(g.querySelector('[data-pd-count]'), 'no served figure heads a list of unsent drafts').toBeNull();
  unmount(app); session.data = null; vi.restoreAllMocks();
});

// R16-07 (RC46): the page moving its own address in answer to the person's input (the builder's picker: Enter on a service
// opens its builder with the door's add=) keeps that input for the address it opens, so the door's change is kept as the
// draft the builder says it is; an address reached with no input still creates nothing
it('an address the page opens in answer to an input keeps that input; one reached without input creates nothing', async () => {
  const hop = () => new Promise<void>((r) => window.addEventListener('hashchange', () => r(), { once: true }));
  document.body.dispatchEvent(new Event('keydown', { bubbles: true }));
  let moved = hop(); store.go('#/services/payments-worker?edit=1&add=cache&r=1607'); await moved;
  expect(store.mayCreate(), 'the input that asked for the address').toBe(true);
  moved = hop(); location.hash = '#/services/payments-worker?edit=1&r=1607b'; await moved;
  expect(store.mayCreate(), 'an address reached with no input of its own').toBe(false);
  moved = hop(); store.go('#/services/payments-worker?edit=1&r=1607c'); await moved;
  expect(store.mayCreate(), 'go with no input carries none').toBe(false);
});
