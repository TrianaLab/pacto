/**
 * The scope switch (Decision 8): Me, My teams or Fleet, kept in localStorage under
 * pacto.scope. Me needs a signed-in person; My teams with no team of one's own opens a
 * chooser whose choice is a filter, never an identity.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entities } = vi.hoisted(() => ({ entities: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api.ts')>()),
  api: { fleetEntities: entities, me: vi.fn() },
}));

import { scope, setScope, setChosenTeams, canScope, scopeQuery } from '../lib/scope.svelte';
import ScopeSwitch from './ScopeSwitch.svelte';

const signedIn = { identity: { login: 'ana' }, signedIn: true, teams: [{ ownerKey: 'team:payments', label: 'payments', why: ['contract-dri'], provenance: 'declared', asOf: '' }] };
const anonymous = { identity: {}, signedIn: false, teams: [] };

let target: HTMLElement;
let component: ReturnType<typeof mount> | null = null;
function render() {
  target = document.createElement('div');
  document.body.appendChild(target);
  component = mount(ScopeSwitch, { target });
  flushSync();
}
const btn = (name: string) => Array.from(target.querySelectorAll('button')).find((b) => b.textContent === name) as HTMLButtonElement;

beforeEach(() => {
  localStorage.clear();
  scope.value = 'fleet'; scope.chosen = []; scope.me = null;
  entities.mockReset();
  entities.mockResolvedValue({ entities: [{ key: 'team:payments', label: 'payments' }, { key: 'team:orders', label: 'orders' }] });
});
afterEach(() => {
  if (component) unmount(component);
  component = null;
  target?.remove();
});

describe('scopeQuery', () => {
  it('sends nothing for the fleet, the scope otherwise, and the chosen teams only when none is derived', () => {
    expect(scopeQuery()).toEqual({});
    scope.me = signedIn as never;
    setScope('me');
    expect(scopeQuery()).toEqual({ scope: 'me' });
    setScope('teams');
    setChosenTeams(['team:orders']);
    expect(scopeQuery()).toEqual({ scope: 'teams' });
    scope.me = anonymous as never;
    expect(scopeQuery()).toEqual({ scope: 'teams', teams: 'team:orders' });
  });

  it('reads the fleet for a scope nobody can resolve', () => {
    scope.me = anonymous as never;
    scope.value = 'me';
    expect(canScope('me')).toBe(false);
    expect(scopeQuery()).toEqual({});
  });

  it('keeps the choice in this browser', () => {
    setScope('teams');
    setChosenTeams(['team:a', 'team:a', 'team:b']);
    expect(localStorage.getItem('pacto.scope')).toBe('teams');
    expect(localStorage.getItem('pacto.teams')).toBe('team:a,team:b');
  });
});

describe('ScopeSwitch', () => {
  it('presses the current scope and switches on a click', () => {
    scope.me = signedIn as never;
    render();
    expect(target.querySelector('[role="group"]')?.getAttribute('aria-labelledby')).toBe('scope-l');
    expect(btn('Fleet').getAttribute('aria-pressed')).toBe('true');
    btn('Me').click(); flushSync();
    expect(scope.value).toBe('me');
    expect(btn('Me').getAttribute('aria-pressed')).toBe('true');
    btn('My teams').click(); flushSync();
    expect(scope.value).toBe('teams');
    expect(btn('My teams').title).toBe('Your teams: payments');
  });

  it('disables Me with a reason when nobody is signed in', () => {
    scope.me = anonymous as never;
    render();
    expect(btn('Me').getAttribute('aria-disabled')).toBe('true');
    expect(btn('Me').title).toBe('Sign in to see your own services');
    btn('Me').click(); flushSync();
    expect(scope.value).toBe('fleet');
  });

  it('lets a reader with no team choose teams, labelled chosen by you', async () => {
    scope.me = anonymous as never;
    render();
    const teams = btn('My teams');
    expect(teams.getAttribute('popovertarget')).toBe('scope-teams');
    teams.click();
    await vi.waitFor(() => expect(target.querySelectorAll('#scope-teams input[type=checkbox]')).toHaveLength(2));
    expect(target.querySelector('#scope-teams')?.textContent).toContain('chosen by you');
    expect(entities).toHaveBeenCalledWith({ kinds: ['owner'], text: undefined, limit: 50 });
    (target.querySelector('#scope-teams input[type=checkbox]') as HTMLInputElement).click(); flushSync();
    expect(scope.chosen).toEqual(['team:payments']);
    btn('Done').click(); flushSync();
    expect(scope.value).toBe('teams');
    expect(btn('My teams').getAttribute('aria-pressed')).toBe('true');
  });
});
