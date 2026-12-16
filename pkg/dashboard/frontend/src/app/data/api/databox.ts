// A data box (#452 Lane M, backup and restore): one configuration of a service that claims an offering holding state
// (PostgreSQL, a bucket, a volume), read from the service's newest published revision, with its backups as the fleet reads them
// (GET /api/fleet/backups: the policy attached to it, what its offering can restore, its runs and the range you can
// return to). Nothing is seeded: what the API does not answer stays absent, and the page says so.
import { api } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { readEnvironments } from './fleet.ts';
import { pageRevision, loadIso, type Revs } from './entity.ts';
import { withQ } from '../../kit/kit.ts';
import { A } from '../../palette.ts';
import type { PaletteItem } from '../../ui.svelte.ts';

export type Backups = Awaited<ReturnType<typeof api.fleetBackups>>;
export type DataBox = { service: string; name: string; offering: string; ref: string; envs: string[]; backups: Backups | null; why?: string };
// the offering a configuration ref names: the last path segment of its repository
export const offeringOfRef = (ref: string) => ref.replace(/^oci:\/\//, '').split('@')[0].split(':')[0].split('/').pop() ?? '';

// The configurations of a service's published revision (pageRevision), each with the offering it claims; null when Pacto could not read it
// uses: the other configurations its values name (an attachment: a backup policy on a database, a certificate on a route)
type RevItems = { configurations?: { items?: { name?: string; ref?: string; values?: { items?: { key?: string; value?: string }[] | null } }[] | null }; interfaces?: { items?: { name?: string; type?: string; port?: number }[] | null }; environments?: { items?: { name: string }[] | null } };
// the published revision of a service (pageRevision) as the fleet details it; null when Pacto could not read it
const serviceOf = async (service: string) => {
  const l = await api.fleetEntities({ kinds: ['service'], name: service, limit: 5 });
  const key = l.entities?.find((e) => e.label === service)?.key;
  // the detail reads entity.ts detail() keeps (det:<kind>:<key>): the service page that shows both reads each once
  return key ? cached(`det:service:${key}`, () => api.fleetEntityDetail('service', key)) : null;
};
const revisionOf = (service: string) => cached(`databox:rev:${service}`, async () => {
  const d = await serviceOf(service);
  if (!d) return null;
  const rev = d.entity.kind === 'service' ? pageRevision((d as { service: Revs }).service)?.key : undefined;
  const r = rev ? await cached(`det:revision:${rev}`, () => api.fleetEntityDetail('revision', rev)) : null;
  return r?.entity.kind === 'revision' ? (r as unknown as { revision: RevItems }).revision : null;
}).catch(() => null);
// gateway: the gateway service a route configuration sends its traffic through (its values.gateway), '' for any other
export async function boxesOf(service: string): Promise<{ name: string; ref: string; offering: string; uses: string[]; gateway: string; values: Record<string, string> }[] | null> {
  const r = await revisionOf(service);
  if (!r) return null;
  const items = r.configurations?.items ?? [];
  const names = new Set(items.map((c) => c.name ?? ''));
  return items.filter((c) => c.ref).map((c) => ({ name: c.name ?? '', ref: c.ref ?? '', offering: offeringOfRef(c.ref ?? ''), uses: [...new Set((c.values?.items ?? []).map((v) => v.value ?? '').filter((v) => v !== c.name && names.has(v)))], gateway: (c.values?.items ?? []).find((v) => v.key === 'gateway')?.value ?? '', values: Object.fromEntries((c.values?.items ?? []).map((v) => [v.key ?? '', v.value ?? ''])) }));
}
// A gateway's base domain in each environment it runs in (r5 B4): the part under "*." of a wildcard host its published
// configurations serve, as each environment's values set it (the service's environment differences), else as set once;
// '' where none is. owner and envs: its team and the environments its Stages deliver. null when Pacto could not read it.
// Any service reads this way, so where the other end of a connection runs is read by one call.
export type GatewayFacts = { owner: string; envs: string[]; domains?: Record<string, string> };
const WILD = /"host(?:name)?":"\*\.([^"]+)"/;
type Diff = { configuration: string; path: string; values?: Record<string, unknown> };
export async function gatewayFacts(name: string): Promise<GatewayFacts | null> {
  const [m, cfgs, d] = await Promise.all([loadIso(name), boxesOf(name), serviceOf(name).catch(() => null)]);
  if (!m) return null;
  const envs = m.stages ?? [];
  // a revision Pacto could not read has unknown domains, never none
  return { owner: m.team, envs, domains: cfgs ? domainsFrom(cfgs, (d as { service?: { placement?: { differences?: Diff[] } } } | null)?.service?.placement?.differences ?? [], envs) : undefined };
}
// the base domain of each environment from a service's configuration values and its environments' differences: a
// configuration whose environments disagree on a host reads each environment's own value (arrays compare whole)
export function domainsFrom(cfgs: readonly { name: string; values: Record<string, string> }[], diffs: readonly Diff[], envs: readonly string[]): Record<string, string> {
  const once = Object.fromEntries(cfgs.map((x) => [x.name, Object.entries(x.values).find(([k, v]) => /host(name)?$/i.test(k) && v.startsWith('*.'))?.[1].slice(2) ?? '']));
  const ds = diffs.filter((x) => x.configuration in once && /host/i.test(x.path + JSON.stringify(x.values ?? {})));
  const wild = (v: unknown) => (typeof v === 'string' ? (v.startsWith('*.') ? v.slice(2) : '') : WILD.exec(JSON.stringify(v ?? null))?.[1] ?? '');
  const domainIn = (env: string) => Object.keys(once).map((cfg) => { const own = ds.filter((x) => x.configuration === cfg); return own.length ? own.map((x) => wild(x.values?.[env])).find(Boolean) ?? '' : once[cfg]; }).find(Boolean) ?? '';
  return Object.fromEntries(envs.map((e) => [e, domainIn(e)]));
}
// the environments a service's published revision declares (its values files), null unread
export const declaredOf = async (service: string): Promise<string[] | null> => { const r = await revisionOf(service); return r ? (r.environments?.items ?? []).map((e) => e.name) : null; };
// the interfaces of a service's published revision a gateway can route (HTTP and gRPC ones; an event interface is not
// routed), each with its port, 0 when the contract names none; null unread
export async function portsOf(service: string): Promise<{ name: string; port: number; protocol: 'http' | 'grpc' }[] | null> {
  const r = await revisionOf(service);
  return r ? (r.interfaces?.items ?? []).filter((i) => i.name && i.type !== 'asyncapi').map((i) => ({ name: i.name!, port: i.port ?? 0, protocol: i.type === 'grpc' ? 'grpc' : 'http' })) : null;
}

// One data box with its backups, read for its page
export async function readDataBox(service: string, name: string, env = ''): Promise<DataBox | null> {
  const [cfgs, dlv] = await Promise.all([boxesOf(service), readEnvironments({ service }).catch(() => null)]);
  const c = cfgs?.find((x) => x.name === name);
  if (!c) return null;
  const envs = [...new Set((dlv?.environments ?? []).filter((m) => m.service === service).map((m) => m.environment).filter(Boolean))] as string[];
  const backups = await api.fleetBackups(service, name, env || envs[0]).catch((e: unknown) => { void e; return null; });
  return { service, ...c, envs, backups };
}
// a box shows its Backups section only when a policy is attached and its offering says what it can restore
export const showsBackups = (b: Backups | null) => !!b?.policy && !!b.restore?.length;

// The addresses of a data box's page (#452 Lane M item 9): the page; its Restore… (?op=restore opens the restore there
// once); its quiet Add a backup, which opens the service's builder on the box
export const boxHref = (service: string, name: string) => `#/services/${encodeURIComponent(service)}/data/${encodeURIComponent(name)}`;
export const restoreHref = (service: string, name: string) => `${boxHref(service, name)}?op=restore`;
export const addBackupHref = (service: string, name: string, env = '') => withQ(`#/services/${encodeURIComponent(service)}`, { edit: '1', env, focus: name });

// The backup commands of a service's data stores (cold test 2, B4; #452 Lane M item 9): a box with a backup it can
// restore from offers its Backups and its Restore, which opens the restore on the box's page; a box with no backup offers
// Add a backup. A service with no data store offers none. backedOnly: only the boxes with a backup (no service named).
const RESTORE_KW = 'restore a database recover point in time snapshot backup rollback earlier';
export function boxCommands(svc: string, stores: readonly Store[], backedOnly = false): PaletteItem[] {
  return stores.flatMap((b) => {
    const what = `the ${b.offering} ${b.name} of ${svc}`;
    if (b.backed) return [A(`Restore ${what}`, restoreHref(svc, b.name), RESTORE_KW), A(`Backups of ${what}`, boxHref(svc, b.name), 'backup backups last backup runs database snapshot')];
    return backedOnly ? [] : [A(`Add a backup to ${what}`, addBackupHref(svc, b.name), 'add a backup protect database snapshot restore')];
  });
}
// A service's data stores (cold test 2, B4): each configuration of its current revision that claims an offering holding
// state, with its backup status; backed: a policy is attached and the offering says what it restores, so the box offers
// Restore…. The service page's Data section and the palette's backup commands read this one list. null: unread.
const DATA = ['relational', 'keyValue', 'object', 'queue', 'volume', 'block'];
// backup: the backup configuration attached to it and its offering, listed with it (null: none)
export type Store = { name: string; offering: string; status: string; tone: 'ok' | 'err' | 'wait'; backed: boolean; backup?: { name: string; offering: string } | null };
export async function storesOf(service: string): Promise<Store[] | null> {
  const cfgs = await boxesOf(service);
  if (!cfgs) return null;
  // offerings.ts loads with the first read that needs it: the page and palette that import this file stay in the first load
  const { familyOf } = await import('./offerings.ts');
  // each offering looked up by its name, never off the catalog's first page
  const fams = new Map(await Promise.all([...new Set(cfgs.map((c) => c.offering))].map(async (o) => [o, await familyOf(o)] as const)));
  return Promise.all(cfgs.filter((c) => DATA.includes(fams.get(c.offering) ?? '')).map(async (c): Promise<Store> => {
    const b = await api.fleetBackups(service, c.name).catch(() => null);
    return { name: c.name, offering: c.offering, backed: showsBackups(b), backup: b?.policy ? { name: b.policy.configuration, offering: b.policy.offering } : null, ...storeStatus(b) };
  }));
}
// The offerings the Data section lists (M11, cold test 3): each store's and the backup's attached to it. Uses lists the rest.
export const dataOfferings = (stores: readonly Store[]) => new Set(stores.flatMap((s) => [s.offering, ...(s.backup ? [s.backup.offering] : [])]));
// Where a box stands, from the lifecycle its Backups read: published and not delivered where it would run, else its
// backup policy and newest run
export function storeStatus(b: Backups | null): Pick<Store, 'status' | 'tone'> {
  const r = b?.runs?.[0];
  if (b?.notDelivered) return { status: `in ${b.notDelivered.version}, not delivered to ${b.environment} yet`, tone: 'wait' };
  if (!b?.policy) return { status: 'no backup', tone: 'wait' };
  if (!r) return { status: 'backup policy, no run yet', tone: 'wait' };
  return r.status === 'succeeded' ? { status: `backed up ${new Date(r.at ?? '').toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}`, tone: 'ok' } : { status: 'last backup failed', tone: 'err' };
}
// The services whose data a backup policy covers, by the backup offerings' users (at most max), for the palette's
// Restore when no service is named. ponytail: one offering-detail read per backup offering, capped; a server query
// for backed-up boxes if catalogs grow many backup offerings.
export async function backedServices(max = 10): Promise<string[]> {
  const { usersOf } = await import('./offerings.ts');
  const l = await cached('databox:backup-offerings', () => api.fleetEntities({ kinds: ['offering'], family: 'backup', limit: 20 })).catch(() => null);
  const users = await Promise.all((l?.entities ?? []).map((o) => usersOf(o.key).catch(() => undefined)));
  return [...new Set(users.flatMap((u) => (u ?? []).map((x) => x.n)))].slice(0, max);
}
