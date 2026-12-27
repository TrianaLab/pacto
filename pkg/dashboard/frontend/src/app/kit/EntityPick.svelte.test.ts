// One field names an entity (maintainer finding, the audit U04 class): EntityPick lists what the fleet holds, refuses a
// value that names nothing (with a create path only where a person may create one), starts a team field at the person's
// own team. Whether a value names one is the server's entity rule (POST /api/field-check). The source scan fails on any other free-text input bound to an entity reference.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import EntityPick from './EntityPick.svelte';
import { nextVersion } from './entities.ts';
import { scope } from './scope.ts';
import { api } from '../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); scope.teams = []; });
const settle = async () => { for (let i = 0; i < 6; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
// the field check (POST /api/field-check, the server's entity rule) answers as the server would for what Pacto reads
const reads = (known: string[]) => vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.rule === 'entity' && !known.includes(b.value.trim()) ? [{ code: 'NotFound', path: b.path ?? 'value', message: `no ${b.what} is called ${b.value.trim()}: pick one Pacto reads` }] : [] }) as never);
const checked = () => new Promise((r) => setTimeout(r, 300));
const meta = { asOf: '2026-12-21T00:00:00Z', completeness: 'complete' };

it('lists the teams Pacto reads, starts at your team, refuses one that does not exist and offers no create path for a team', async () => {
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ label: 'payments', key: 'team:payments', services: 2 }, { label: 'growth', key: 'team:growth', services: 1 }], count: 2, total: 2, ...meta } as never);
  scope.teams = ['data'];
  const check = reads(['data', 'growth', 'payments']);
  const host = document.createElement('div'); document.body.append(host);
  const props = $state({ value: '', ok: true });
  apps.push(mount(EntityPick, { target: host, props: { kind: 'team', label: 'Owner', get value() { return props.value; }, set value(v) { props.value = v; }, get ok() { return props.ok; }, set ok(v) { props.ok = v; } } }));
  await settle();
  expect(props.value, 'your own team first').toBe('data');
  expect([...host.querySelectorAll('datalist option')].map((o) => (o as HTMLOptionElement).value)).toEqual(['data', 'growth', 'payments']);
  const inp = host.querySelector<HTMLInputElement>('[data-entity-pick="team"]')!;
  inp.value = 'nope'; inp.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(props.ok, 'unchecked is never ready').toBe(false);
  await checked(); await settle();
  expect(check).toHaveBeenLastCalledWith(expect.objectContaining({ rule: 'entity', what: 'team', value: 'nope' }));
  expect(props.ok).toBe(false);
  // round 3 W04: nothing is said mid-word; the message shows once the person leaves the field
  expect(host.querySelector('[data-code="NotFound"]'), 'no message while typing').toBeNull();
  expect(inp.getAttribute('aria-invalid')).toBeNull();
  inp.dispatchEvent(new Event('blur')); await settle();
  expect(host.querySelector('[data-code="NotFound"]')!.textContent).toBe('no team is called nope: pick one Pacto reads');
  expect(inp.getAttribute('aria-invalid')).toBe('true');
  expect(host.querySelector('.ferr a'), 'a team is picked, never typed into being').toBeNull();
  inp.value = 'growth'; inp.dispatchEvent(new Event('input', { bubbles: true })); await checked(); await settle();
  expect(props.ok).toBe(true);
});

it('offers the create path where a person may create one, and a disabled field is never checked', async () => {
  vi.spyOn(api, 'fleetClusters').mockResolvedValue({ hub: { name: 'hub' }, clusters: [] } as never);
  const check = reads(['hub']);
  const host = document.createElement('div'); document.body.append(host);
  apps.push(mount(EntityPick, { target: host, props: { kind: 'cluster', label: 'Cluster', value: 'x' } }));
  host.querySelector('input')!.dispatchEvent(new Event('blur')); await checked(); await settle();
  expect(host.querySelector('[data-code="NotFound"]')!.textContent).toContain('no cluster is called x');
  expect(host.querySelector('.ferr a')!.getAttribute('href')).toBe('#/sources/add-cluster');
  const off = document.createElement('div'); document.body.append(off); check.mockClear();
  apps.push(mount(EntityPick, { target: off, props: { kind: 'cluster', label: 'Cluster', value: 'gone', disabled: true } }));
  await checked(); await settle();
  expect(check).not.toHaveBeenCalled();
});

it('suggests the next version', () => {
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
