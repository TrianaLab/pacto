// R12-26 (RC50): Review and publish opens in one placement, the side panel at the right edge: a declaration or a claim
// (Declare, a slide dialog), a CVE exception (a route drawer) and a connection (ChangeFlow's drawer) alike, never a centred
// modal of its own. Every ChangeFlow host that is a page step uses ChangeFlow's drawer; every slide dialog is drawn as one.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import Frame from '../Frame.svelte';
import Declare from './Declare.svelte';
import { ui } from '../ui.svelte.ts';
import { api } from '../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await new Promise((r) => setTimeout(r)); } flushSync(); };

it('a claim reviews in the side panel, never a centred modal', async () => {
  vi.spyOn(api, 'fleetDeclare').mockReturnValue(new Promise(() => {}) as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(Declare, { target: g, props: { serviceKey: 'ext:stripe', name: 'stripe', kind: 'external system' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-declare]')!.click(); await settle();
  const dlg = document.querySelector('[role=dialog]')!;
  expect(dlg.classList.contains('slide'), 'drawn at the right edge, as a drawer is').toBe(true);
  const css = readFileSync(join(__dirname, '../styles/views.css'), 'utf8');
  expect(css).toMatch(/#dlg-root \.dlg\.slide \{[^}]*right: 0/);
});

it('the connect flow reviews in ChangeFlow\'s drawer, not inline under the page stepper', () => {
  expect(readFileSync(join(__dirname, '../views/ops/ViewConnect.svelte'), 'utf8')).toMatch(/<ChangeFlow [^>]*\bdrawer\b/);
});
