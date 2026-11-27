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

import { scope, showingOf, showingQuery, showingKeys } from '../lib/scope.svelte';
// @ts-expect-error — Svelte component has no declaration file
import ShowingChip from './ShowingChip.svelte';
import { listbox } from '../testkit.svelte.ts';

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
const select = () => listbox(target, 'Showing:');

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
    // Several teams, your teams among them, make one list of owner keys.
    expect(showingQuery('mine,team:orders', withTeam as never)).toEqual({ scope: 'teams', teams: 'team:payments,team:orders' });
    expect(showingKeys('team:orders,team:payments,mine', withTeam as never)).toEqual(['team:orders', 'team:payments']);
    expect(showingKeys('all', withTeam as never)).toEqual([]);
  });
});

describe('ShowingChip', () => {
  it('offers everything first, then your teams and every team, searchable, and writes the URL', async () => {
    scope.me = withTeam as never;
    await render();
    expect(select().value).toBe('mine');
    expect(select().labels()).toEqual(['Everything', 'Your teams (payments)', 'payments', 'orders']);
    expect(select().searchable).toBe(true);
    expect(target.querySelector('[data-testid="showing-clear"]')).toBeNull();
    select().pick('team:orders');
    expect(location.hash).toBe('#/fleet?showing=mine%2Cteam%3Aorders');
  });

  it('picks several teams, sums them up, and a chip removes one', async () => {
    location.hash = '#/fleet?showing=team%3Apayments%2Cteam%3Aorders';
    scope.me = anonymous as never;
    await render('team:payments,team:orders');
    expect(select().value).toBe('team:payments,team:orders');
    expect(select().text).toBe('payments and 1 more');
    (target.querySelector('[aria-label="Remove orders"]') as HTMLButtonElement).click();
    expect(location.hash).toBe('#/fleet?showing=team%3Apayments');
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
    expect(select().text).toBe('Everything');
    expect(select().labels()).toEqual(['Everything', 'payments', 'orders']);
  });
});

describe('ShowingChip with many teams', () => {
  it('searches the teams, and picking Everything goes back to the default', async () => {
    entities.mockResolvedValue({ entities: Array.from({ length: 40 }, (_, i) => ({ key: `team:t${i}`, label: `t${i}` })) });
    location.hash = '#/fleet?showing=team%3At3';
    scope.me = anonymous as never;
    await render('team:t3');
    expect(select().text).toBe('t3');
    expect(select().search('t3')).toEqual(['t3', 't30', 't31', 't32', 't33', 't34', 't35', 't36', 't37', 't38', 't39']);
    select().pick('');
    expect(location.hash).toBe('#/fleet');
  });
});
