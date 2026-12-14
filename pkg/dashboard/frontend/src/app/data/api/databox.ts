// A data box (#452 Lane M, backup and restore): one configuration of a service that claims an offering holding state
// (PostgreSQL, a bucket, a volume), read from the service's newest published revision, with its backups as the fleet reads them
// (GET /api/fleet/backups: the policy attached to it, what its offering can restore, its runs and the range you can
// return to). Nothing is seeded: what the API does not answer stays absent, and the page says so.
import { api } from '../../../lib/api.ts';
import { cached } from '../core.ts';

export type Backups = Awaited<ReturnType<typeof api.fleetBackups>>;
export type DataBox = { service: string; name: string; offering: string; ref: string; envs: string[]; backups: Backups | null; why?: string };
// the offering a configuration ref names: the last path segment of its repository
export const offeringOfRef = (ref: string) => ref.replace(/^oci:\/\//, '').split('@')[0].split(':')[0].split('/').pop() ?? '';

// The revision a service page builds every section from: the newest published (fleet ServiceDetailData.PublishedRevision),
// whether or not anything runs it yet; what runs is read from its targets beside it. A server that predates it answers the
// current revision.
type Revs = { publishedRevision?: { key?: string; version?: string }; currentRevision?: { key?: string; version?: string } };
export const pageRevision = (s: Revs) => s.publishedRevision ?? s.currentRevision;
// The configurations of a service's published revision (pageRevision), each with the offering it claims; null when Pacto could not read it
// uses: the other configurations its values name (an attachment: a backup policy on a database, a certificate on a route)
type RevItems = { configurations?: { items?: { name?: string; ref?: string; values?: { items?: { key?: string; value?: string }[] | null } }[] | null }; interfaces?: { items?: { name?: string; type?: string; port?: number }[] | null } };
// the published revision of a service (pageRevision) as the fleet details it; null when Pacto could not read it
const revisionOf = (service: string) => cached(`databox:rev:${service}`, async () => {
  const l = await api.fleetEntities({ kinds: ['service'], name: service, limit: 5 });
  const key = l.entities?.find((e) => e.label === service)?.key;
  if (!key) return null;
  // the detail reads entity.ts detail() keeps (det:<kind>:<key>): the service page that shows both reads each once
  const d = await cached(`det:service:${key}`, () => api.fleetEntityDetail('service', key));
  const rev = d.entity.kind === 'service' ? pageRevision((d as { service: Revs }).service)?.key : undefined;
  const r = rev ? await cached(`det:revision:${rev}`, () => api.fleetEntityDetail('revision', rev)) : null;
  return r?.entity.kind === 'revision' ? (r as unknown as { revision: RevItems }).revision : null;
}).catch(() => null);
// gateway: the gateway service a route configuration sends its traffic through (its values.gateway), '' for any other
export async function boxesOf(service: string): Promise<{ name: string; ref: string; offering: string; uses: string[]; gateway: string }[] | null> {
  const r = await revisionOf(service);
  if (!r) return null;
  const items = r.configurations?.items ?? [];
  const names = new Set(items.map((c) => c.name ?? ''));
  return items.filter((c) => c.ref).map((c) => ({ name: c.name ?? '', ref: c.ref ?? '', offering: offeringOfRef(c.ref ?? ''), uses: [...new Set((c.values?.items ?? []).map((v) => v.value ?? '').filter((v) => v !== c.name && names.has(v)))], gateway: (c.values?.items ?? []).find((v) => v.key === 'gateway')?.value ?? '' }));
}
// the interfaces of a service's published revision a gateway can route (HTTP and gRPC ones; an event interface is not
// routed), each with its port, 0 when the contract names none; null unread
export async function portsOf(service: string): Promise<{ name: string; port: number; protocol: 'http' | 'grpc' }[] | null> {
  const r = await revisionOf(service);
  return r ? (r.interfaces?.items ?? []).filter((i) => i.name && i.type !== 'asyncapi').map((i) => ({ name: i.name!, port: i.port ?? 0, protocol: i.type === 'grpc' ? 'grpc' : 'http' })) : null;
}

// One data box with its backups, read for its page
export async function readDataBox(service: string, name: string, env = ''): Promise<DataBox | null> {
  const [cfgs, dlv] = await Promise.all([boxesOf(service), Promise.resolve().then(() => api.deliveryEnvironments({ service })).catch(() => null)]);
  const c = cfgs?.find((x) => x.name === name);
  if (!c) return null;
  const envs = [...new Set((dlv?.environments ?? []).filter((m) => m.service === service).map((m) => m.environment).filter(Boolean))] as string[];
  const backups = await api.fleetBackups(service, name, env || envs[0]).catch((e: unknown) => { void e; return null; });
  return { service, ...c, envs, backups };
}
// a box shows its Backups section only when a policy is attached and its offering says what it can restore
export const showsBackups = (b: Backups | null) => !!b?.policy && !!b.restore?.length;
