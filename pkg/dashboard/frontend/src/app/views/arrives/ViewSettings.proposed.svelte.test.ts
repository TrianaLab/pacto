// R11-09 (RC03): a change sent to team platform is an overlay over the published settings after a reload, never the page's
// own edits: no "1 setting changed" card and no second Review and publish, only the value marked as waiting
import { it, expect, afterEach, vi } from 'vitest';

let sv: typeof import('svelte');
const apps: object[] = [];
afterEach(() => { apps.splice(0).forEach((a) => sv.unmount(a as never)); document.body.innerHTML = ''; vi.restoreAllMocks(); localStorage.clear(); });
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await sv.tick(); await Promise.resolve(); } sv.flushSync(); };

it('R11-09: after a reload the proposal is marked waiting and offers no second send', async () => {
  const bob = { name: 'bob', issuer: 'https://idp', subject: '^bob@example\\.com$' };
  const values = { declare: { defaultApprovers: { bootstrap: [bob] } } };
  // the pending store as a send left it (data/write.ts pacto.pending), read on module load as after a reload
  localStorage.setItem('pacto.pending', JSON.stringify([{ id: 'blockDraftAsk:1', op: 'blockDraftAsk', kind: 'settings', name: 'settings', keys: ['settings:settings'], at: Date.now(), state: 'waits', who: 'platform', draft: 'd7', body: { kind: 'settings', values } }]));
  vi.resetModules();
  sv = await import('svelte');
  const { session } = await import('../../../lib/session.svelte.ts');
  session.data = { mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never; session.loaded = true;
  const { default: ViewSettings } = await import('./ViewSettings.svelte');
  const schema = { type: 'object', properties: { declare: { type: 'object', properties: { defaultApprovers: { type: 'object', properties: { bootstrap: { type: 'array', items: { type: 'object' } } } } } } } };
  const decl = { schema, history: [{ kind: 'settings', name: 'settings', ref: 'reg/pacto-settings:settings-1@sha256:a', values: { declare: { defaultApprovers: { bootstrap: [] } } } }], write: true, agents: [] };
  location.hash = '#/settings/people';
  apps.push(sv.mount(ViewSettings, { target: document.body, props: { route: { path: '/settings/people', seg: ['settings', 'people'], query: new URLSearchParams() }, decl: decl as never } }));
  await settle();
  expect(document.querySelector('[data-set-waits]'), 'the banner says the change waits').not.toBeNull();
  expect(document.querySelector('#set-pend'), 'no unsaved change card, so no second send').toBeNull();
  expect(document.querySelector('[data-cf-publish]')).toBeNull();
  const row = document.querySelector('[data-skey="declare.defaultApprovers.bootstrap"]')!;
  expect(row.querySelector('[data-set-pill]')?.getAttribute('data-set-pill')).toBe('waits');
  expect(row.textContent).toMatch(/proposed .*not applied yet/);
  expect(row.querySelector('input'), 'Alice edits the settings (her change goes to team platform)').not.toBeNull();
});

// the class (RC03): a proposal read from the pending store is never copied into a page's editable state, so no page shows
// what it sent as its own unsaved edit. Every view and kit file is walked; an assignment (not a $derived) of a proposal read fails.
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
it('R11-09 class: no page assigns a proposal overlay to its editable state', () => {
  const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(svelte|ts)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
  const bad = walk(join(__dirname, '..', '..')).filter((f) => /(^|[^.\w])\w+\s*=\s*(proposedEdits|proposedSettings|pendingBody)\(/m.test(readFileSync(f, 'utf8').replace(/\$derived\([^\n]*/g, '')));
  expect(bad).toEqual([]);
});
