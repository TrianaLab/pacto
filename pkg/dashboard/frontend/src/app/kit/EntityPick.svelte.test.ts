// One field names an entity (maintainer finding, the audit U04 class): EntityPick lists what the fleet holds, refuses a
// value that names nothing (with a create path only where a person may create one), starts a team field at the person's
// own team; a version reads semver. The source scan fails on any other free-text input bound to an entity reference.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import EntityPick from './EntityPick.svelte';
import { semverWhy, nextVersion, unknownEntity } from './entities.ts';
import { scope } from './scope.ts';
import { api } from '../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); scope.mine = []; });
const settle = async () => { for (let i = 0; i < 6; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
const meta = { asOf: '2026-12-21T00:00:00Z', completeness: 'complete' };

it('lists the teams Pacto reads, starts at your team, refuses one that does not exist and offers no create path for a team', async () => {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ label: 'payments', key: 'team:payments', services: 2 }, { label: 'growth', key: 'team:growth', services: 1 }], count: 2, total: 2, ...meta } as never);
  scope.mine = [{ label: 'data', key: 'team:data' }];
  const host = document.createElement('div'); document.body.append(host);
  const props = $state({ value: '', ok: true });
  apps.push(mount(EntityPick, { target: host, props: { kind: 'team', label: 'Owner', get value() { return props.value; }, set value(v) { props.value = v; }, get ok() { return props.ok; }, set ok(v) { props.ok = v; } } }));
  await settle();
  expect(props.value, 'your own team first').toBe('data');
  expect([...host.querySelectorAll('datalist option')].map((o) => (o as HTMLOptionElement).value)).toEqual(['data', 'growth', 'payments']);
  const inp = host.querySelector<HTMLInputElement>('[data-entity-pick="team"]')!;
  inp.value = 'nope'; inp.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(props.ok).toBe(false);
  // round 3 W04: nothing is said mid-word; the message shows once the person leaves the field
  expect(host.querySelector('[data-code="ArgumentInvalid"]'), 'no message while typing').toBeNull();
  inp.dispatchEvent(new Event('blur')); await settle();
  expect(host.querySelector('[data-code="ArgumentInvalid"]')!.textContent).toBe('No team is called nope: pick one Pacto reads.');
  expect(host.querySelector('.ferr a'), 'a team is picked, never typed into being').toBeNull();
  inp.value = 'growth'; inp.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(props.ok).toBe(true);
});

it('offers the create path where a person may create one, and never rejects on a read that failed', () => {
  expect(unknownEntity('cluster', 'x', ['hub'])).toContain('No cluster is called x');
  expect(unknownEntity('cluster', 'x', null), 'unread is never a refusal').toBe('');
  expect(unknownEntity('team', '', ['a'])).toBe('');
});

it('reads a version as semver and suggests the next one', () => {
  expect(semverWhy('1.0.0')).toBe('');
  expect(semverWhy('1.2.3-rc.1')).toBe('');
  expect(semverWhy('v1')).toContain('not a version');
  expect(nextVersion()).toBe('1.0.0');
  expect(nextVersion('1.4.2')).toBe('1.5.0');
});

// The class check: across every route, an input bound to an entity reference (an owner, team, cluster, environment,
// service or offering, by its bound variable or its data- attribute) is the shared EntityPick, never a free-text field
it('lets no route bind a free-text input to an entity reference', () => {
  const root = join(__dirname, '..');
  const files = readdirSync(root, { recursive: true }).map(String).filter((f) => f.endsWith('.svelte') && !f.endsWith('EntityPick.svelte'));
  const ENTITY_INPUT = /<input(?![^>]*type="(?:checkbox|radio|search|datetime-local|date|number|hidden)")[^>]*(?:bind:value=\{[^}]*\b(?:owner|team|cluster|env|environment|service|svc|offering)\b[^}]*\}|data-[a-z-]+="(?:owner|team|cluster|environment|service|offering)")[^>]*>/;
  const hits = files.filter((f) => ENTITY_INPUT.test(readFileSync(join(root, f), 'utf8'))).map((f) => relative(root, join(root, f)));
  expect(hits).toEqual([]);
}, 120_000);
