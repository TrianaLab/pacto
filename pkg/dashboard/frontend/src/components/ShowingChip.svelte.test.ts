/**
 * The Showing filter (amendment 26g): Home, Delivery and Metrics narrow to a team through
 * the URL key `showing`. With no key the page starts by role: your teams, else everything.
 * "clear" goes back to that default. A team picked here only filters.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { entities } = vi.hoisted(() => ({ entities: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api.ts')>()),
  api: { fleetEntities: entities, me: vi.fn() },
}));

import { scope, showingOf, showingQuery } from '../lib/scope.svelte';
// @ts-expect-error — Svelte component has no declaration file
import ShowingChip from './ShowingChip.svelte';

const withTeam = { identity: { login: 'ana' }, signedIn: true, teams: [{ ownerKey: 'team:payments', label: 'payments', why: ['contract-dri'], provenance: 'declared', asOf: '' }] };
const anonymous = { identity: {}, signedIn: false, teams: [] };

let target: HTMLElement;
let component: ReturnType<typeof mount> | null = null;
async function render(showing?: string) {
  target = document.createElement('div');
  document.body.appendChild(target);
  component = mount(ShowingChip, { target, props: { showing } });
  for (let i = 0; i < 3; i++) await Promise.resolve();
  flushSync();
}
const select = () => target.querySelector('select') as HTMLSelectElement;

beforeEach(() => {
  location.hash = '#/fleet';
  scope.me = null;
  entities.mockReset();
  entities.mockResolvedValue({ entities: [{ key: 'team:payments', label: 'payments' }, { key: 'team:orders', label: 'orders' }] });
});
afterEach(() => {
  if (component) unmount(component);
  component = null;
  target?.remove();
});

describe('showingOf and showingQuery', () => {
  it('start by role: your teams with a team, else everything', () => {
    expect(showingOf(undefined, withTeam as never)).toBe('mine');
    expect(showingOf(undefined, anonymous as never)).toBe('all');
    // "mine" without a team cannot resolve: everything.
    expect(showingOf('mine', anonymous as never)).toBe('all');
    expect(showingOf('team:orders', anonymous as never)).toBe('team:orders');
  });
  it('turn a value into what a read appends', () => {
    expect(showingQuery('all')).toEqual({});
    expect(showingQuery('mine')).toEqual({ scope: 'teams' });
    expect(showingQuery('team:orders')).toEqual({ scope: 'teams', teams: 'team:orders' });
  });
});

describe('ShowingChip', () => {
  it('offers your teams, everything and every team, and writes the URL', async () => {
    scope.me = withTeam as never;
    await render();
    expect(select().value).toBe('');
    expect([...select().options].map((o) => o.textContent)).toEqual(['Your teams (payments)', 'Everything', 'payments', 'orders']);
    expect(target.querySelector('[data-testid="showing-clear"]')).toBeNull();
    select().value = 'team:orders';
    select().dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet?showing=team%3Aorders');
  });

  it('a filter away from the role default offers clear, which removes the key', async () => {
    location.hash = '#/fleet?showing=all';
    scope.me = withTeam as never;
    await render('all');
    (target.querySelector('[data-testid="showing-clear"]') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet');
  });

  it('with no team, everything is the default and "Your teams" is not offered', async () => {
    scope.me = anonymous as never;
    await render();
    expect(select().value).toBe('');
    expect([...select().options].map((o) => o.textContent)).toEqual(['Everything', 'payments', 'orders']);
  });
});

describe('ShowingChip with many teams', () => {
  it('is a search field whose placeholder is the default, and emptying it goes back to it', async () => {
    entities.mockResolvedValue({ entities: Array.from({ length: 40 }, (_, i) => ({ key: `team:t${i}`, label: `t${i}` })) });
    location.hash = '#/fleet?showing=team%3At3';
    scope.me = anonymous as never;
    await render('team:t3');
    const input = target.querySelector('input[type="search"]') as HTMLInputElement;
    expect(input.placeholder).toBe('Everything');
    expect(input.value).toBe('t3');
    input.value = '';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new Event('change', { bubbles: true }));
    expect(location.hash).toBe('#/fleet');
  });
});
