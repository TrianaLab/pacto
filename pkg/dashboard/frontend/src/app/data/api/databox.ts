// A data box (#452 Lane M, backup and restore): one configuration of a service that claims an offering holding state
// (PostgreSQL, a bucket, a volume), read from the service's newest published revision, with its backups as the fleet reads them
// (GET /api/fleet/backups: the policy attached to it, what its offering can restore, its runs and the range you can
// return to). Nothing is seeded: what the API does not answer stays absent, and the page says so.
import { api } from '../../../lib/api.ts';
import { cached } from '../core.ts';
import { builderHref } from '../../kit/doors.ts';
import { releaseOf } from '../previews.ts';
import { readEnvironments } from './fleet.ts';
import { historyOf } from './changes.ts';
import { pageRevision, loadIso, securityOf, detail, type Revs } from './entity.ts';
import { withQ, localStamp, plural, andList, tzLabel } from '../../kit/kit.ts';
import { A } from '../../palette.ts';
import { NO_PIT } from '../../kit/vocab.ts';
import type { PaletteItem } from '../../ui.svelte.ts';
import type { RequestStatus } from './offerings.ts';
import type { VulnFacts, SevCounts } from '../verdict.ts';
import { prereqsOf, blocksOfRevision, hostsByRule, type Prereq } from '../prereq.ts';

export type Backups = Awaited<ReturnType<typeof api.fleetBackups>>;
// env: the environment the page acts in (the one asked for, else the first where it runs); blocked: each environment where
// Back up now and Restore cannot act, with why (r4 C13: only those are closed); attached: what attaches to it (its
// values name another configuration: a backup, a certificate), shown on it and never as a use of its own (r4 C12)
export type DataBox = { service: string; name: string; offering: string; ref: string; envs: string[]; backups: Backups | null; why?: string; env?: string; blocked?: Record<string, string>; attached?: { name: string; offering: string }[]; status?: RequestStatus | null; nd?: Record<string, { version: string; added?: string }> };
// the offering a configuration ref names: the last path segment of its repository
export const offeringOfRef = (ref: string) => ref.replace(/^oci:\/\//, '').split('@')[0].split(':')[0].split('/').pop() ?? '';

// The configurations of a service's published revision (pageRevision), each with the offering it claims; null when Pacto could not read it
// uses: the other configurations its values name (an attachment: a backup policy on a database, a certificate on a route)
type RevItems = { configurations?: { items?: { name?: string; ref?: string; values?: { items?: { key?: string; value?: string }[] | null } }[] | null }; interfaces?: { items?: { name?: string; type?: string; port?: number }[] | null }; environments?: { items?: { name: string }[] | null } };
// the published revision of a service (pageRevision) as the fleet details it; null when Pacto could not read it
const serviceOf = async (service: string) => {
  // one list read per service, however many loaders ask at once (prereqsFor reads it beside revisionOf)
  const l = await cached(`databox:svc:${service}`, () => api.fleetEntities({ kinds: ['service'], name: service, limit: 5 }));
  const key = l.entities?.find((e) => e.label === service)?.key;
  // the detail reads entity.ts detail() keeps (det:<kind>:<key>): the service page that shows both reads each once
  return key ? cached(`det:service:${key}`, () => api.fleetEntityDetail('service', key)) : null;
};
// one revision's detail, the read entity.ts detail() keeps; a digest the fleet does not hold is null
const revDetail = (k: string) => detail('revision', k);
const revisionOf = (service: string) => cached(`databox:rev:${service}`, async () => {
  const d = await serviceOf(service);
  if (!d) return null;
  const rev = d.entity.kind === 'service' ? pageRevision((d as { service: Revs }).service)?.key : undefined;
  const r = rev ? await revDetail(rev) : null;
  return r?.entity.kind === 'revision' ? (r as unknown as { revision: RevItems }).revision : null;
}).catch(() => null);
// cold test 13 C7: the blocks a promotion creates or removes where it lands: the configurations of the revision it moves to
// (to, a digest) that the one it replaces (from) does not hold, and the other way round. [] when Pacto cannot read them.
const blockName = (n: string, o: string) => (n === o || !o ? n : `${n} (${o})`);
export async function effectsOf(service: string, to?: string, from?: string, env = '', runningKey = ''): Promise<string[]> {
  if (!to?.startsWith('sha256:')) return [];
  const rev = (k: string) => revDetail(k)
    .then((r) => (r?.entity.kind === 'revision' ? (r as unknown as { revision: RevItems }).revision : null), () => null);
  // what the target runs now: the revision the change moves from, else the one the fleet sees running there (cold test 16
  // C2: a digest the fleet does not hold read as "nothing runs there"); something runs there that Pacto cannot read: nothing
  // is claimed
  const [now, was0] = await Promise.all([rev(`${service}@${to}`), from?.startsWith('sha256:') ? rev(`${service}@${from}`) : null]);
  const was = was0 ?? (runningKey ? await rev(runningKey) : null);
  if (!now || ((from || runningKey) && !was)) return [];
  const blocks = (r: RevItems | null) => new Map((r?.configurations?.items ?? []).filter((c) => c.ref).map((c) => {
    const v = (k: string) => c.values?.items?.find((x) => x.key === k)?.value ?? '';
    return [c.name ?? '', { offering: offeringOfRef(c.ref ?? ''), gateway: v('gateway'), host: v('host') }];
  }));
  const a = blocks(now), b = blocks(was);
  // a route's address in env, as that environment's values set it (the service's differences), else the one host it names
  const routes = env && [...a].some(([n, x]) => x.gateway && !b.has(n)) ? await routesOf(service).catch(() => null) : null;
  for (const [n, x] of a) x.host = routes?.find((r) => r.route === n)?.byEnv[env] || x.host;
  return [...[...a].filter(([n]) => !b.has(n)).map(([n, x]) => blockLine(service, 'add', n, x)), ...[...b].filter(([n]) => !a.has(n)).map(([n, x]) => blockLine(service, 'remove', n, x))];
}
// cold test 16 C4: what one gate renderer (verdict.ts changeGates) needs to say a gate's value against its threshold: the
// readiness the version declares and the minimum it sets (its revision). cold test 17 B1: the vulnerability facts are those
// of the version being promoted (its revision's signed evidence), never the service's running version, which is named apart
// (other) only when it is a different version. Each is absent when unread.
export type GateFacts = { min?: number | null; has?: number | null; vuln?: VulnFacts | null };
type RevSec = { version?: string; readiness?: { score?: number; minScore?: number }; security?: { status?: string; reason?: string; open?: SevCounts } };
export async function gateFactsOf(service: string, to?: string): Promise<GateFacts> {
  const [r, d] = await Promise.all([
    to?.startsWith('sha256:') ? revDetail(`${service}@${to}`).then((x) => (x?.entity.kind === 'revision' ? (x as unknown as { revision: RevSec }).revision : null), () => null) : null,
    serviceOf(service).catch(() => null),
  ]);
  const sec = d?.entity.kind === 'service' ? securityOf((d as unknown as { service: Parameters<typeof securityOf>[0] }).service) : null;
  const other = sec && sec.version && sec.version !== r?.version ? { version: sec.version, open: { ...sec.open } } : null;
  const vuln: VulnFacts | null = r ? { version: r.version, status: r.security?.status, reason: r.security?.reason, open: r.security?.open ?? null, other } : null;
  return { min: r?.readiness?.minScore ?? null, has: r?.readiness?.score ?? null, vuln };
}
export const withFacts = <G extends { type: string }>(gs: readonly G[], f: GateFacts | null | undefined): G[] =>
  !f ? [...gs] : gs.map((g) => (g.type === 'readiness' ? { ...g, min: f.min ?? (g as { min?: number | null }).min ?? null, has: f.has } : g.type === 'vuln' ? { ...g, vuln: f.vuln } : g));
// cold test 16 C2: the ONE change summary of a promotion, read by the confirm dialog, the decision page (before and after
// Approve) and Home. It diffs what the TARGET environment runs now against the version being promoted, never against the
// previous version: what it creates or removes there, every published version in between that ships with it, and the
// waiting decision it replaced. runs: the version the target runs now, '' when unread.
export type ChangeSummary = { effects: string[]; carries: string[]; supersedes: string[]; runs: string };
const semv = (v: string) => (v.match(/^v?(\d+)\.(\d+)\.(\d+)/)?.slice(1).map(Number) ?? null);
const vcmp = (a: number[], b: number[]) => a[0] - b[0] || a[1] - b[1] || a[2] - b[2];
// the published versions strictly between the one a target runs and the one promoted, oldest first
export function carriedBetween(versions: readonly string[], runs: string, to: string): string[] {
  const r = semv(runs), t = semv(to);
  if (!r || !t) return [];
  return [...new Set(versions)].filter((v) => { const x = semv(v); return !!x && vcmp(x, r) > 0 && vcmp(x, t) < 0; }).sort((a, b) => vcmp(semv(a)!, semv(b)!));
}
export async function changeSummary(service: string, o: { to?: string; toVersion?: string; from?: string; fromVersion?: string; env: string; superseded?: readonly string[] }): Promise<ChangeSummary> {
  const h = await historyOf(service).catch(() => null);
  const running = h?.running?.find((r) => r.environment === o.env);
  const runs = o.fromVersion || running?.version || '';
  const versions = (h?.groups ?? []).flatMap((g) => (g.steps ?? []).flatMap((s) => [s.version, s.through].filter((v): v is string => !!v)));
  const effects = await effectsOf(service, o.to, o.from, o.env, running?.key ?? '');
  const carries = carriedBetween([...versions, ...(o.superseded ?? [])], runs, o.toVersion ?? '');
  // a superseded decision counts once it is newer than what runs there (an old one replaced long ago is history)
  return { effects, carries, supersedes: runs ? carriedBetween(o.superseded ?? [], runs, o.toVersion ?? '') : [], runs };
}
// the versions a delivery ships beside the one promoted, in words; Review says it before the publish too
export const carriesLine = (env: string, runs: string, carries: readonly string[]) => `Also ships ${andList([...carries])}: ${env} runs ${runs}, so ${carries.length === 1 ? 'its changes come' : 'their changes come'} too`;
// the summary in words, one line each, the same on every surface
export function summaryLines(s: ChangeSummary, env: string): string[] {
  return [
    ...s.effects.map((e) => `${e} in ${env}`),
    ...(s.carries.length ? [carriesLine(env, s.runs, s.carries)] : []),
    ...(s.supersedes.length ? [`Approving it also closes the waiting ${andList(s.supersedes)} decision for ${env}`] : []),
  ];
}
// One line per block a change adds or removes (cold test 15 C3), what the approve dialog lists under What will happen: a
// route says the gateway and the address it answers at, never its configuration name; any other block its name and offering
function blockLine(svc: string, how: 'add' | 'remove', name: string, b: { offering: string; gateway?: string; host?: string }): string {
  if (b.gateway) return how === 'add' ? `Routes ${svc} through ${b.gateway}${b.host ? `, answering at https://${b.host}/` : ''}` : `Stops routing ${svc} through ${b.gateway}`;
  return `${how === 'add' ? 'Creates' : 'Removes'} ${blockName(name, b.offering)}`;
}
// cold test 14 B3 and 17 B2: the one loader of a published revision's prerequisite findings (to: a digest; absent: the
// service's current revision) in envs, read by the service page, the approve dialog and the decision page alike, so
// they list the same findings, with each route's own address per environment and the service team as owner of its
// workload change; [] when Pacto cannot read the revision
export async function prereqsFor(service: string, o: { to?: string; envs: readonly string[]; delivered?: boolean }): Promise<Prereq[]> {
  const rev = o.to?.startsWith('sha256:') ? revDetail(`${service}@${o.to}`).then((x) => (x?.entity.kind === 'revision' ? (x as unknown as { revision: RevItems }).revision : null), () => null) : o.to ? Promise.resolve(null) : revisionOf(service);
  const [r, d, m] = await Promise.all([rev, serviceOf(service).catch(() => null), loadIso(service).catch(() => null)]);
  if (!r) return [];
  const boxes = boxesFrom(r), gateways = await gatewayEnvs(boxes);
  const hosts = Object.fromEntries(byRule(service, routeHosts(boxes, diffsOf(d)), gateways, o.envs).map((x) => [x.route, x.byEnv]));
  return prereqsOf(blocksOfRevision(boxes, hosts), { svc: service, envs: o.envs, gateways, ...(m?.team ? { owner: m.team } : {}), ...(o.delivered ? { delivered: true } : {}) });
}
// (the approve dialog before a delivery; delivered: the decision page once it delivered)
export const prereqsAt = (service: string, to: string | undefined, envs: readonly string[], delivered = false): Promise<Prereq[]> => (to?.startsWith('sha256:') ? prereqsFor(service, { to, envs, delivered }) : Promise.resolve([]));
// cold test 17 C2: what a delivery to env still waits on: each data block of the service that does not report Ready there
// and each certificate not issued yet, with the reason in a few words. A delivery reads as verified only once this is
// empty, so "verified" never sits beside "no report yet"; [] when nothing waits (or Pacto read none of it)
export async function waitingIn(service: string, env: string): Promise<{ name: string; why: string }[]> {
  const [stores, boxes, m] = await Promise.all([storesOf(service).catch(() => null), boxesOf(service).catch(() => null), loadIso(service).catch(() => null)]);
  const data = (stores ?? []).flatMap((x) => { const r = x.envs?.find((e) => e.env === env); return r && r.run?.phase !== 'Ready' && r.tone !== 'ok' ? [{ name: x.name, why: r.run?.words || r.status || NO_REPORT }] : []; }); // a backup that succeeded there proves it runs (R18-54)
  const certs = (boxes ?? []).filter((b) => b.values.host && b.values.issuer).flatMap((b) => { const ph = m?.claims.find((c) => c.offering === b.offering)?.phase ?? ''; return ph === 'ready' ? [] : [{ name: b.name, why: ph === 'failed' ? 'not issued: a problem' : ph ? 'being issued' : 'not issued yet' }]; });
  return [...data, ...certs];
}
// the words of a delivery that landed while some of what it creates has not reported: "delivered, waiting for postgresql to
// report (no report yet)"; '' when nothing waits
export const waitingSaid = (ws: readonly { name: string; why: string }[]) => (ws.length ? `delivered, waiting for ${andList(ws.map((w) => w.name))} to report (${andList([...new Set(ws.map((w) => `${ws.length > 1 ? w.name + ': ' : ''}${w.why}`))])})` : '');
// the environments each gateway the boxes route through runs in, as the prerequisite rule reads them (unread: absent)
export async function gatewayEnvs(boxes: readonly { gateway: string }[]): Promise<Record<string, GatewayFacts | undefined>> {
  const gs = [...new Set(boxes.map((b) => b.gateway).filter(Boolean))];
  return Object.fromEntries(await Promise.all(gs.map(async (g) => [g, (await gatewayFacts(g).catch(() => null)) ?? undefined] as const)));
}
// gateway: the gateway service a route configuration sends its traffic through (its values.gateway), '' for any other
export async function boxesOf(service: string): Promise<ReturnType<typeof boxesFrom> | null> {
  const r = await revisionOf(service);
  return r ? boxesFrom(r) : null;
}
// a revision's configurations as boxes: what boxesOf and the approve dialog's prerequisites (prereqsAt) both read
function boxesFrom(r: RevItems) {
  const items = r.configurations?.items ?? [];
  const names = new Set(items.map((c) => c.name ?? ''));
  return items.filter((c) => c.ref).map((c) => ({ name: c.name ?? '', ref: c.ref ?? '', offering: offeringOfRef(c.ref ?? ''), uses: [...new Set((c.values?.items ?? []).map((v) => v.value ?? '').filter((v) => v !== c.name && names.has(v)))], gateway: (c.values?.items ?? []).find((v) => v.key === 'gateway')?.value ?? '', values: Object.fromEntries((c.values?.items ?? []).map((v) => [v.key ?? '', v.value ?? ''])) }));
}
// A gateway's base domain in each environment it runs in (r5 B4): the part under "*." of a wildcard host its published
// configurations serve, as each environment's values set it (the service's environment differences), else as set once;
// '' where none is. owner and envs: its team and the environments its Stages deliver; certs: the hosts its certificates
// cover (cold test 16 C1, unread when its revision is). null when Pacto could not read it.
// Any service reads this way, so where the other end of a connection runs is read by one call.
// running: the environments a target reports the gateway running in (cold test 17 B2: delivered is not running)
export type GatewayFacts = { owner: string; envs: string[]; running?: string[]; domains?: Record<string, string>; certs?: string[] };
const WILD = /"host(?:name)?":"\*\.([^"]+)"/;
type Diff = { configuration: string; path: string; values?: Record<string, unknown> };
export async function gatewayFacts(name: string): Promise<GatewayFacts | null> {
  const [m, cfgs, d] = await Promise.all([loadIso(name), boxesOf(name), serviceOf(name).catch(() => null)]);
  if (!m) return null;
  const envs = m.stages ?? [];
  // a revision Pacto could not read has unknown domains, never none
  return { owner: m.team, envs, running: [...new Set(m.targets.map((t) => t.env).filter(Boolean))], domains: cfgs ? domainsFrom(cfgs, (d as { service?: { placement?: { differences?: Diff[] } } } | null)?.service?.placement?.differences ?? [], envs) : undefined, ...(cfgs ? { certs: cfgs.filter((x) => x.values.issuer && x.values.host).map((x) => x.values.host) } : {}) };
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
// The routes of a service's published revision through a gateway (cold test 10 C16): each with the interface it routes
// and its declared host in each environment, the environment's own value where its values file sets one, else the one set
// once. null when Pacto could not read the revision.
export type RouteFacts = { gateway: string; route: string; iface: string; host: string; byEnv: Record<string, string> };
export async function routesOf(service: string): Promise<RouteFacts[] | null> {
  const [cfgs, d] = await Promise.all([boxesOf(service), serviceOf(service).catch(() => null)]);
  return cfgs ? byRule(service, routeHosts(cfgs, diffsOf(d)), await gatewayEnvs(cfgs)) : null;
}
// cold test 17 B2: each route's address in every environment its gateway has a base domain in, the host rule filling what
// the differences of a revision not delivered yet do not show (hostsByRule), so the service page, the approve dialog and
// Review name the same address per environment
const byRule = (service: string, rs: RouteFacts[], gws: Readonly<Record<string, GatewayFacts | undefined>>, envs?: readonly string[]): RouteFacts[] =>
  rs.map((x) => { const ds = gws[x.gateway]?.domains; return { ...x, byEnv: hostsByRule(service, x.host, envs ?? Object.keys(ds ?? {}), ds, x.byEnv) }; });
const diffsOf = (d: unknown): Diff[] => (d as { service?: { placement?: { differences?: Diff[] } } } | null)?.service?.placement?.differences ?? [];
// each route configuration's gateway and its address in every environment whose values differ (the placement differences)
function routeHosts(cfgs: readonly { name: string; gateway: string; values: Record<string, string> }[], diffs: readonly Diff[]): RouteFacts[] {
  const hostOf = (v: unknown) => (typeof v === 'string' ? v : typeof v === 'object' && v && 'host' in v ? String((v as { host: unknown }).host ?? '') : '');
  return cfgs.filter((x) => x.gateway).map((x) => {
    const own = diffs.filter((f) => f.configuration === x.name && /host/i.test(f.path + JSON.stringify(f.values ?? {})));
    const byEnv = Object.fromEntries(own.flatMap((f) => Object.entries(f.values ?? {}).map(([e, v]) => [e, hostOf(v)] as const)).filter(([, h]) => h));
    return { gateway: x.gateway, route: x.name, iface: x.values.interface ?? '', host: x.values.host ?? '', byEnv };
  });
}
// the environments a service's published revision declares (its values files), null unread
export const declaredOf = async (service: string): Promise<string[] | null> => { const r = await revisionOf(service); return r ? (r.environments?.items ?? []).map((e) => e.name) : null; };
// What attaches to what among a service's configurations (r4 C12; a target's values name what attaches to it, as the
// builder writes it): to, each target offering with the names attached to it; on, the offerings that attach to another
export function attachmentsOf(cfgs: readonly { name: string; offering: string; uses: string[] }[]): { to: Map<string, string[]>; on: Set<string> } {
  const to = new Map<string, string[]>(), on = new Set<string>();
  for (const t of cfgs) for (const u of t.uses) { to.set(t.offering, [...(to.get(t.offering) ?? []), u]); const o = cfgs.find((x) => x.name === u)?.offering; if (o) on.add(o); }
  return { to, on };
}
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
  const read = (e: string) => api.fleetBackups(service, name, e).catch((x: unknown) => { void x; return null; });
  const { requestStatus } = await import('./offerings.ts');
  const [per, status] = await Promise.all([Promise.all((envs.length ? envs : ['']).map(async (e) => [e, await read(e)] as const)), requestStatus(c.offering, service).catch(() => null)]);
  const blocked = Object.fromEntries(per.filter(([e, b]) => e && b?.notDelivered).map(([e, b]) => [e, `${service} ${b!.notDelivered!.version} does not run in ${e} yet`]));
  const at = env || envs.find((e) => !blocked[e]) || envs[0] || '';
  const backups = per.find(([e]) => e === at)?.[1] ?? (at ? await read(at) : per[0][1]);
  const attached = (cfgs ?? []).filter((x) => c.uses.includes(x.name)).map((x) => ({ name: x.name, offering: x.offering }));
  const nd = Object.fromEntries(per.filter(([e, b]) => e && b?.notDelivered).map(([e, b]) => [e, b!.notDelivered!]));
  return { service, ...c, envs, backups, env: at, blocked, attached, status, nd };
}
// cold test 15 C2: each environment a box is delivered to, standing as the one rule says (boxRun), with the Secret and
// reason its provider's report there names; [] while what its provider reports is unread
export function runsOf(box: Pick<DataBox, 'name' | 'envs' | 'status' | 'nd' | 'backups'>): { env: string; run: BoxRun; secret: string; reason: string }[] {
  if (!box.status) return [];
  const prov = box.status.provisioning;
  return box.envs.map((e) => {
    const mine = prov.filter((p) => (!p.entry || p.entry === box.name) && (!p.environment || p.environment === e)), r = mine.at(-1);
    const nd = box.nd?.[e] ?? (box.backups?.environment === e ? box.backups.notDelivered : undefined);
    return { env: e, run: boxRun(e, mine.map((p) => p.phase ?? ''), nd), secret: r?.secret ?? '', reason: r?.reason ?? '' };
  });
}
// The recovery record of a box in one environment (cold test 11 B3), as the fleet answers it (fleet.Recovery): the
// earliest and latest moment a restore reaches and whether any moment between is reachable (a continuous log) or only
// its backups'. The data page, the store summary, the header and the restore dialog read this one record, and the
// restore gate judges the same one, so a moment one refuses the others refuse too.
export type Recovery = NonNullable<Backups['range']>;
// What a restore of a box can start from (cold test 10 B2), from the one backup inventory and recovery record the
// restore gate also reads (fleet.BoxRuns, fleet.Recovery): a backup only when one succeeded, a point in time only when
// the record keeps a continuous log; from: the default choice, '' when neither is possible (why says so). runs null:
// not read yet, so nothing is offered.
export function restoreChoices(box: string, runs: readonly { status?: string }[] | null, range: Recovery | null | undefined, now?: Date): { backup: boolean; pit: boolean; from: 'snapshot' | 'pitr' | ''; why: string } {
  if (!runs) return { backup: false, pit: false, from: '', why: `Pacto is reading the backups of ${box}` };
  const rv = recoveryOf(range, now);
  const backup = runs.some((r) => r.status === 'succeeded'), pit = rv.kind === 'moments' && !rv.empty;
  const why = rv.kind === 'moments' ? `There is no backup to restore from yet, and ${rv.words.charAt(0).toLowerCase()}${rv.words.slice(1)}` : `There is no backup to restore from: ${box} has no backup yet, and ${NO_PIT}. Back it up first.`;
  return { backup, pit, from: backup ? 'snapshot' : pit ? 'pitr' : '', why: backup || pit ? '' : why };
}
// The one recovery record as every surface reads it (cold test 12 B1): the data page's card, the store summary and the
// header, the restore dialog's option, field and check. It is the fleet's record (fleet.Recovery) read at now: with a
// continuous log the latest moment is now, never the moment the record was read, and the window is inclusive at both
// ends at the field's precision (whole minutes): first is the record's earliest moment rounded up to its minute, last is
// now rounded down. Every time reads in the time zone of the field it is typed into (tz). empty: a continuous log with no
// whole minute to return to yet (a database created seconds ago). refusal(at) is the rule the restore gate refuses by
// (fleet.BackupRange.Refusal) in the dialog's words.
export type RecoveryView = {
  kind: 'none' | 'backups' | 'moments'; first: Date | null; last: Date | null; empty: boolean; tz: string;
  // the field's bounds (datetime-local values), the sentence the page and the dialog say, the short status and why the
  // point in time cannot be picked ('' when it can)
  min?: string; max?: string; words: string; summary: string; pitWhy: string;
  refusal: (at: Date) => string;
};
// why a database without a backup bucket cannot return to a moment, said the same way on every surface (kit/vocab.ts)
export { NO_PIT };
// What a restore will allow once a change is delivered (cold test 13 C14), from the same facts the recovery record reads:
// a backup policy gives its backups, a backup bucket gives any moment. The review, the canvas and the data page say it so.
export function restoreAllows(o: { backup: boolean; bucket: boolean }): string {
  if (o.backup && o.bucket) return 'a restore can return to one of its backups or to any moment since the bucket was set';
  if (o.backup) return `a restore can return to one of its backups; ${NO_PIT}`;
  return o.bucket ? 'a restore can return to any moment from then on' : '';
}
// R8-35 (RC34): the zone a time sits beside, named the one way every page names it (kit.ts tzLabel: GMT+1, CET)
export const timeZone = () => tzLabel();
const MIN = 6e4;
const stampOf = (d: Date) => localStamp(d.toISOString());
export function recoveryOf(r: Recovery | null | undefined, now: Date = new Date()): RecoveryView {
  const tz = timeZone();
  if (!r) return { kind: 'none', first: null, last: null, empty: true, tz, words: '', summary: 'no backup', pitWhy: NO_PIT, refusal: () => `There is nothing to restore from: no backup yet, and ${NO_PIT}.` };
  const from = r.from ? new Date(r.from) : null, to = r.to ? new Date(r.to) : null;
  if (!r.continuous) {
    // cold test 14 M8: one backup reads as one moment, never "from 13:14 to 13:14"
    const one = from && to && stampOf(from) === stampOf(to);
    return { kind: 'backups', first: from, last: to, empty: !from, tz, words: one ? `You can return to its one backup, taken at ${stampOf(to!)} (${tz}).` : `You can return to one of its backups, from ${from ? stampOf(from) : 'the oldest'} to ${to ? stampOf(to) : 'the newest'} (${tz}).`,
      summary: to ? `backed up ${stampOf(to)}` : 'no backup', pitWhy: `it returns only to one of its backups: ${NO_PIT}`, refusal: () => `It returns only to one of its backups: ${NO_PIT}.` };
  }
  const end = new Date(Math.max(+now, to ? +to : 0)); // a continuous log reaches now
  const first = from ? new Date(Math.ceil(+from / MIN) * MIN) : null, last = new Date(Math.floor(+end / MIN) * MIN);
  const empty = !first || +first > +last;
  // cold test 13 C14: the earliest moment is when it started recording changes (the bucket was set), which may be later
  // than when the database was created, so the words never call it "when it was created"
  const since = r.since === 'created' ? 'when it started recording changes' : `${plural(r.days ?? 0, 'day')} ago, as far back as it keeps changes`;
  const why = r.since === 'created' ? 'it recorded no changes before then' : `it keeps changes for ${plural(r.days ?? 0, 'day')}`;
  const nothing = `Nothing to return to yet: it started recording changes at ${from ? stampOf(from) : 'a moment Pacto does not know'}, and the first whole minute it can return to is ${first ? stampOf(first) : 'unknown'} (${tz}).`;
  return {
    kind: 'moments', first, last, empty, tz, min: first ? stampOf(first).replace(' ', 'T') : undefined, max: stampOf(last).replace(' ', 'T'),
    words: empty ? nothing : `You can return to any moment from ${stampOf(first!)} (${since}) to now, ${stampOf(last)} (${tz}).`,
    summary: empty ? 'nothing to return to yet' : `returns to any moment since ${stampOf(first!)}`,
    pitWhy: empty ? 'nothing to return to yet' : '',
    refusal: (at) => {
      if (Number.isNaN(+at)) return 'Pick a moment.';
      if (empty) return nothing;
      if (from && +at < +from) return `The earliest moment it can return to is ${stampOf(first!)} (${tz}): ${why}.`;
      if (+at > +end) return `The latest moment it can return to is now, ${stampOf(last)} (${tz}).`;
      return '';
    },
  };
}
// cold test 15 C7: the moment a point-in-time restore starts at: the newest backup that finished inside the window, a
// moment a person knows the data was good, else the latest moment; '' when nothing can be picked. A datetime-local value.
export function pitDefault(rv: RecoveryView, runs: readonly { status?: string; at?: string; taken?: string }[]): { value: string; backup: string } {
  if (rv.kind !== 'moments' || rv.empty || !rv.max) return { value: '', backup: '' };
  const ok = runs.map((r) => r.at ?? r.taken ?? '').filter((t, i) => t && (runs[i].status ?? 'succeeded') === 'succeeded').sort().reverse()
    .map((t) => new Date(Math.floor(+new Date(t) / MIN) * MIN)).find((d) => (!rv.first || +d >= +rv.first) && (!rv.last || +d <= +rv.last));
  return ok ? { value: stampOf(ok).replace(' ', 'T'), backup: stampOf(ok) } : { value: rv.max, backup: '' };
}
// Why a restore to the moment at cannot be done from the record, '' when it can (recoveryOf)
export const recoveryRefusal = (r: Recovery | null | undefined, at: Date, now?: Date) => recoveryOf(r, now).refusal(at);
// The record in one sentence, read by the data page and the dialog (recoveryOf); '' with no record
export const recoveryWords = (r: Recovery | null | undefined, now?: Date) => recoveryOf(r, now).words;
// What a restore changes (cold test 11 C11), built from its target and mode as the restore gate words it
// (delivery.restoreReplaces): into the namespace the data came from it replaces the data the service reads there, the
// current data snapshotted first; into a new namespace a copy lands there and nothing that runs is touched.
// consumers: who reads the service, as the dialog counts them ("3 consumers"), told they see the data as it was then
// pick: a point in time is chosen and no valid moment is typed yet, so it says "the moment you pick", never a backup or
// a moment the record refuses (cold test 12 C11)
// cold test 16 M4: the data is said by the environment it lives in (where), never a namespace; a copy restored apart names
// the namespace it goes to, the one thing a person types there
export function restoreImpact(o: { box: string; svc: string; ns: string; where?: string; tns?: string; snapshot?: string; at?: string; consumers?: string; pick?: boolean }): string {
  // cold test 13 C14: nothing picked yet reads "the backup you pick", never a newest backup that may not exist
  const from = o.snapshot ? `backup ${o.snapshot}` : o.at ? `the moment ${localStamp(o.at)}` : o.pick ? 'the moment you pick' : 'the backup you pick';
  const box = o.box || 'the data';
  const env = o.where || 'its environment';
  if (o.tns && o.tns !== o.ns) return `A copy of ${box} from ${from} is restored apart, into ${o.tns}; what ${o.svc} reads in ${env} is not touched.`;
  // cold test 14 C8: a service nobody reads says so, never "its 0 consumers" (consumers 'none'). U40 (RC35): the service is
  // named once, and an environment of the service's own name is not named again ("replaces the data pay reads, so it sees…").
  // Cold test 16 M4: the sentence names the environment, never the namespace
  const where = o.where && o.where !== o.svc ? ` in ${o.where}` : '';
  const sees = o.consumers === 'none' ? ', so it sees the data as it was then; it has no consumers' : o.consumers ? `, so it and its ${o.consumers.replace(/^its /, '')} see the data as it was then` : '';
  return `Restoring ${box} from ${from} replaces the data ${o.svc} reads${where}${sees}. The current data is snapshotted before anything changes, so you can go back to it.`;
}
// What holds a backup, in words (cold test 12 C11): every list of runs and the restore dialog say it this way, never as
// Kind.group; an unknown kind reads as a backup
const BACKUP_KIND: Record<string, string> = { VolumeSnapshot: 'volume snapshot', 'Backup.velero.io': 'objects backup', 'Backup.postgresql.cnpg.io': 'database backup' };
export const backupKind = (kind?: string) => (kind ? BACKUP_KIND[kind] ?? 'backup' : 'backup');
// restoreRuns (unified audit round 1, U40, RC35): the backups a restore of one box offers, the box's own kind first: a
// database backup, then a volume snapshot, and a namespace's objects backup (Velero) last, newest first within a kind.
// The dialog preselects the first, so a database restore never starts from an objects backup while one of its own exists.
const KIND_RANK: Record<string, number> = { 'Backup.postgresql.cnpg.io': 0, VolumeSnapshot: 1, 'Backup.velero.io': 2 };
export function restoreRuns<R extends { kind?: string; taken?: string }>(runs: readonly R[]): R[] {
  const rank = (r: R) => KIND_RANK[r.kind ?? ''] ?? 1;
  return [...runs].sort((a, b) => rank(a) - rank(b) || (b.taken ?? '').localeCompare(a.taken ?? ''));
}
// Why Back up now or Restore cannot act on a box yet, '' when it can (cold test 12 C9): the one availability check the
// data page's buttons, the palette's Restore and the dialog all read, so every entry point gives the same reason. where:
// the environments it runs in; env: the one chosen ('' when none is: Pacto never picks one for a destructive action);
// backups: the box as read in env.
export function opBlocked(o: { svc: string; box: string; where: readonly string[]; env: string; backups: Backups | null; op: 'restore' | 'backup' }): string {
  if (!o.where.length) return `${o.svc} runs in no environment yet: back up and restore act on what runs.`;
  if (!o.env) return `Choose where first: ${o.svc} runs in ${andList([...o.where])}, and Pacto never picks one for a backup or a restore.`;
  const nd = o.backups?.notDelivered;
  if (nd) return `Deliver ${o.svc} ${nd.version} to ${o.env} first: ${o.env} runs ${o.svc} ${nd.running}, which does not have ${o.box} yet.`;
  return '';
}
// Where a box runs (cold test 10 C9, C16): the environments its service's Stages deliver where the version that has the
// box actually runs, never one that still runs an older version (blocked). Every environment list of the box reads this.
export const runsIn = (b: Pick<DataBox, 'envs' | 'blocked'>) => b.envs.filter((e) => !b.blocked?.[e]);
// One row per environment (cold test 10 C9): the first report of each environment, so two reports of one box in one
// environment never draw it twice.
export const perEnvironment = <T extends { environment?: string | null }>(rows: readonly T[]): T[] => [...new Map(rows.map((r) => [r.environment ?? '', r] as const).reverse()).values()].reverse();
// a box shows its Backups section when its offering says what it can restore and a policy is attached, or it keeps a
// write-ahead log of its own (cold test 11 B3): then the section shows the record, and Back up now waits for a policy
export const showsBackups = (b: Backups | null) => !!b?.restore?.length && (!!b.policy || !!b.range?.continuous);

// The addresses of a data box's page (#452 Lane M item 9): the page; its Restore… (?op=restore opens the restore there
// once); its quiet Add a backup, which opens the service's builder on the box
export const boxHref = (service: string, name: string) => `#/services/${encodeURIComponent(service)}/data/${encodeURIComponent(name)}`;
export const restoreHref = (service: string, name: string) => `${boxHref(service, name)}?op=restore`;
export const addBackupHref = (service: string, name: string, env = '') => builderHref({ svc: service, env, focus: name });
// cold test 13 C13: a disabled reason's fix opens the builder on the box with its backup bucket field focused
export const bucketHref = (service: string, name: string, env = '') => builderHref({ svc: service, env, focus: name, field: 'backupBucket' });

// The backup commands of a service's data stores (cold test 2, B4; #452 Lane M item 9): a box with a backup it can
// restore from offers its Backups and its Restore, which opens the restore on the box's page; a box with no backup offers
// Add a backup. A service with no data store offers none. backedOnly: only the boxes with a backup (no service named).
const RESTORE_KW = 'restore a database recover point in time snapshot backup rollback earlier';
export function boxCommands(svc: string, stores: readonly Store[], backedOnly = false): PaletteItem[] {
  return stores.flatMap((b) => {
    const what = `the ${boxLabel(b)} of ${svc}`;
    if (b.backed) return [A(`Restore ${what}`, restoreHref(svc, b.name), RESTORE_KW), A(`Backups of ${what}`, boxHref(svc, b.name), 'backup backups last backup runs database snapshot')];
    return backedOnly ? [] : [A(`Add a backup to ${what}`, addBackupHref(svc, b.name), 'add a backup protect database snapshot restore')];
  });
}
// A service's data stores (cold test 2, B4): each configuration of its current revision that claims an offering holding
// state, with its backup status; backed: a policy is attached and the offering says what it restores, so the box offers
// Restore…. The service page's Data section and the palette's backup commands read this one list. null: unread.
const DATA = ['relational', 'keyValue', 'object', 'queue', 'volume', 'block'];
// backup: the backup configuration attached to it and its offering, listed with it (null: none)
// attached: what attaches to it (its values name another configuration), listed on it; live: where it stands as its provider
// reports it (Ready, Creating, Problem), '' when no report names it (r4 C12); kind: what it is in words, from its
// offering's family (the postgresql database, the cache bucket), the one word every label of it uses (cold test 12 C9);
// envs: where it stands in each environment it runs in (cold test 12 C7), one status per environment
// arrives: the version it first arrives in, set where that version does not run yet; asked: the restores asked for and not
// done yet in any environment (cold test 13 M4)
// noBackupIn: the environments where it keeps no backup (keepsNoBackup), the one record its warnings read (cold test 14 C5)
export type Store = { name: string; offering: string; status: string; tone: 'ok' | 'warn' | 'err' | 'wait'; noBackupIn?: string[]; backed: boolean; backup?: { name: string; offering: string } | null; attached?: { name: string; offering: string }[]; live?: string; kind?: string; envs?: { env: string; status: string; tone: Store['tone']; arrives?: string; added?: string; run?: BoxRun }[]; asked?: number; askedIn?: string[] };
// the word a data offering's family reads as
const KIND_WORD: Record<string, string> = { relational: 'database', keyValue: 'cache', object: 'bucket', queue: 'queue', volume: 'volume', block: 'volume' };
export const kindWord = (family: string) => KIND_WORD[family] ?? 'data store';
// how a box is named in a label: "postgresql database" for a box named after its offering or its kind, else
// "postgresql database reports": never "postgresql postgresql"
export const boxLabel = (b: Pick<Store, 'name' | 'offering' | 'kind'>) => [...new Set([b.offering, b.kind, b.name].filter(Boolean))].join(' ');
// cold test 13 B6: the one selector that sorts a service's blocks: a block is data from its catalog kind (DATA), never from
// where it is delivered; a kind that could not be read rejects, so no reader ever files a database under Uses
export async function storesOf(service: string): Promise<Store[] | null> {
  const cfgs = await boxesOf(service);
  if (!cfgs) return null;
  // offerings.ts loads with the first read that needs it: the page and palette that import this file stay in the first load
  const { familyOf, requestStatus } = await import('./offerings.ts');
  // each offering looked up by its name, never off the catalog's first page
  const fams = new Map(await Promise.all([...new Set(cfgs.map((c) => c.offering))].map(async (o) => [o, await familyOf(o, true)] as const)));
  // cold test 12 C8: the environments it runs in, each read as its data page reads it, so the summary never says "no run
  // yet" for a backup the page lists in another environment
  const dlv = await readEnvironments({ service }).catch(() => null);
  const envs = [...new Set((dlv?.environments ?? []).filter((m) => m.service === service).map((m) => m.environment).filter(Boolean))] as string[];
  // cold test 15 C6: a data block another one names (a database's backup bucket) is an attachment of it, listed on its row
  // ("with bucket") and never as a store of its own
  const attachedTo = new Set(cfgs.filter((c) => DATA.includes(fams.get(c.offering) ?? '')).flatMap((c) => c.uses));
  return Promise.all(cfgs.filter((c) => DATA.includes(fams.get(c.offering) ?? '') && !attachedTo.has(c.name)).map(async (c): Promise<Store> => {
    // ponytail: one backups read per store and environment, and one offering-detail read per store; a per-service read if stores grow many
    const [per, st] = await Promise.all([Promise.all((envs.length ? envs : ['']).map((e) => api.fleetBackups(service, c.name, e).catch(() => null))), requestStatus(c.offering, service).catch(() => null)]);
    const phases = (st?.provisioning ?? []).filter((p) => !p.entry || p.entry === c.name);
    const live = liveWord(phases.map((p) => p.phase));
    const b = per.find((x) => x?.policy) ?? per[0] ?? null;
    const bs = backupStatus(per.map((x, i) => [envs[i] ?? '', x] as const));
    const toneOf = storeTone;
    // cold test 15 C2: each environment reads the one rule its page reads (runsOf)
    const nds = Object.fromEntries(envs.flatMap((e, i) => (per[i]?.notDelivered ? [[e, per[i]!.notDelivered!]] : [])));
    const runs = runsOf({ name: c.name, envs, status: st ?? { uses: false, provisioning: [], owner: '' }, nd: nds, backups: null });
    const byEnv = runs.map(({ env: e, run }, i) => {
      const nd = nds[e];
      if (nd) return { env: e, status: '', tone: 'wait' as const, arrives: nd.version, ...(nd.added ? { added: nd.added } : {}), run };
      const s = storeStatus(per[i]);
      // cold test 18 R18-54/55 (RC06): with no provider report, a box under a backup policy reads by its backup, one short
      // phrase ("backed up 13:09", "no backup yet"), never "no report yet" chained beside it
      const backedUp = run.phase === 'unreported' && !!per[i]?.policy && !!s.status;
      return { env: e, status: backedUp ? s.status : [run.words, s.status].filter(Boolean).join(', '), tone: toneOf(run.phase === 'unreported' ? '' : run.phase, s), run };
    });
    const worst = byEnv.length ? byEnv.reduce<Store['tone']>((w, e) => (TONE_RANK[e.tone] < TONE_RANK[w] ? e.tone : w), 'ok') : toneOf(live, bs);
    return { name: c.name, offering: c.offering, kind: kindWord(fams.get(c.offering) ?? ''), backed: per.some(showsBackups), backup: b?.policy ? { name: b.policy.configuration, offering: b.policy.offering } : null,
      attached: cfgs.filter((x) => c.uses.includes(x.name)).map((x) => ({ name: x.name, offering: x.offering })), live, status: [live, bs.status].filter(Boolean).join(' · ') || 'no report yet', tone: worst, envs: byEnv,
      asked: per.flatMap((x) => x?.pending ?? []).filter((x) => x.type !== 'backup').length, askedIn: envs.filter((_, i) => (per[i]?.pending ?? []).some((x) => x.type !== 'backup')), noBackupIn: envs.filter((_, i) => keepsNoBackup(per[i])) };
  }));
}
// The backup status of a box across the environments it runs in (cold test 12 C8): the newest backup any of them took
// speaks first, then a failed one, then what the first says; with several environments it names the one it is about.
export function backupStatus(per: readonly (readonly [string, Backups | null])[], now = new Date()): Pick<Store, 'status' | 'tone'> {
  const all = per.map(([e, b]) => ({ e, b, s: storeStatus(b, now), at: b?.runs?.find((r) => r.status === 'succeeded')?.at ?? '' }));
  const pick = all.filter((x) => x.s.tone === 'ok').sort((x, y) => y.at.localeCompare(x.at))[0] ?? all.find((x) => x.s.tone === 'err') ?? all[0];
  if (!pick) return { status: '', tone: 'wait' };
  return { ...pick.s, status: pick.s.status && per.length > 1 && pick.e ? `${pick.s.status} in ${pick.e}` : pick.s.status };
}
// The data and backup status a service's header says (cold test 10 C12), from the same stores its Data section lists:
// each store with where it stands and its backup, worst tone first; null while unread or with no store.
// order: the service's environments in ladder order (its Where it runs), so every list reads test before prod
export function dataSummary(stores: readonly Store[] | null, order: readonly string[] = []): { text: string; tone: Store['tone'] } | null {
  if (!stores?.length) return null;
  const rank = TONE_RANK, worst = [...stores].sort((a, b) => rank[a.tone] - rank[b.tone]);
  const shown = worst.slice(0, 3).map((s) => `${s.name}: ${statusLine(s, order)}`), more = stores.length - shown.length;
  return { text: `${shown.join(' · ')}${more > 0 ? ` · ${plural(more, 'more data store')}` : ''}`, tone: worst[0].tone };
}
// cold test 14 C5: the tone of a store from where its provider says it stands (lw) and its backup status (s): Ready is
// green; a failed or missing backup speaks over it, a backup still on its way never does
export const storeTone = (lw: string, s: Pick<Store, 'status' | 'tone'>): Store['tone'] => (lw === 'Problem' || s.tone === 'err' ? 'err' : s.tone === 'warn' ? 'warn' : lw === 'Creating' ? 'wait' : lw === 'Ready' ? 'ok' : s.status ? s.tone : 'wait');
// cold test 14 C9: the version a box comes in is the newest (never "arrives with", which the copy lint holds as stub copy) (a newer publish replaces one that waits), and the one it
// was added in is said apart when older; every status line of a box says it this way
export const arrivesWords = (version: string, added?: string) => { const v = releaseOf(version), a = added ? releaseOf(added) : ''; return a && a !== v ? `added in ${a}, it comes with ${v}` : `it comes with ${v}`; };
// worst first: what a list of tones reads as
const TONE_RANK = { err: 0, warn: 1, wait: 2, ok: 3 } as const;
// Where a store stands, in one line (cold test 13 C5): each environment in ladder order (order), said once, and the
// version it first arrives in where that version does not run yet ("Ready in test, not in prod yet (it comes with
// 1.9.0)"). The header and the Data section both say it this way, so they never disagree.
export function statusLine(s: Pick<Store, 'status' | 'envs'>, order: readonly string[] = []): string {
  const at = (e: string) => { const i = order.indexOf(e); return i < 0 ? order.length : i; };
  const es = [...(s.envs ?? [])].sort((a, b) => at(a.env) - at(b.env));
  if (!es.length) return s.status;
  const nd = es.find((e) => e.arrives);
  // cold test 15 M5: environments that stand the same are said once ("Ready, no backup in test and prod")
  const groups = new Map<string, string[]>();
  for (const e of es) { const k = e.arrives ? '\0' : e.status; groups.set(k, [...(groups.get(k) ?? []), e.env]); }
  const words = [...groups].map(([k, en]) => (k === '\0' ? `not in ${andList(en)} yet` : k === NO_REPORT ? `${NO_REPORT} from ${andList(en)}` : `${k} in ${andList(en)}`));
  return `${words.join(', ')}${nd ? ` (${arrivesWords(nd.arrives!, nd.added)})` : ''}`;
}
// cold test 15 M7: what waits in each environment for a person, named from the stores' records: a restore of a box asked
// for there. The Stage's waiting line reads it when the Stage names no version that waits.
export const waitsIn = (stores: readonly Store[] | null): Record<string, string> =>
  Object.fromEntries((stores ?? []).flatMap((s) => (s.askedIn ?? []).map((e) => [e, `a restore of ${s.name}`] as const)));
// The offerings the Data section lists (M11, cold test 3): each store's and everything attached to it. Uses lists the rest.
// U08: the offerings among those a service claims that hold data, by the family rule storesOf reads, so the Data section
// lists a claimed database the current revision names no configuration of, never "no database" beside it under Uses
export async function dataClaims(offerings: readonly string[]): Promise<Set<string>> {
  const { familyOf } = await import('./offerings.ts');
  const fs = await Promise.all([...new Set(offerings)].map(async (o) => [o, await familyOf(o, true).catch(() => '')] as const));
  return new Set(fs.filter(([, f]) => DATA.includes(f ?? '')).map(([o]) => o));
}
// claimedData (round 3 W19, RC49): the data offerings a service claims through its dependencies, the claims the service
// page lists under Data beside its stores (U08); My requests reads it with storesOf, so a request is listed whether or not
// its configuration exists yet. [] when Pacto cannot read the service.
export async function claimedData(service: string): Promise<string[]> {
  const d = await serviceOf(service).catch(() => null);
  if (!d || d.entity.kind !== 'service') return [];
  const key = d.entity.key, rel = (d as { service: { relationships?: { items?: { relation?: string; from?: { key?: string }; to?: { offering?: string } }[] | null } } }).service.relationships?.items ?? [];
  return [...(await dataClaims(rel.filter((r) => r.relation === 'dependency' && r.from?.key === key && r.to?.offering).map((r) => r.to!.offering!)))];
}
export const dataOfferings = (stores: readonly Store[]) => new Set(stores.flatMap((s) => [s.offering, ...(s.backup ? [s.backup.offering] : []), ...(s.attached ?? []).map((a) => a.offering)]));
// cold test 14 C5, 15: the one rule for a box that keeps no backup is the server's (fleet keepsNoBackup): its offering keeps
// backups, no backup policy is attached and it records its changes in no bucket. The Backups answer says it (noBackup) and
// the service's NoBackup item on the Fix list reads the same rule. It holds for a box whose version has not arrived there
// yet too (it reads the newest version), so an approval that brings it there warns before it lands.
export const keepsNoBackup = (b: Backups | null) => !!b?.noBackup;
// The warnings a missing backup raises in an environment (cold test 14 C5), from the stores' one record (noBackupIn): the
// Data section's row, the header and the approve dialog say the same sentence and link to the same fix.
// env: one environment (the approve dialog's), '' for every environment it lacks one in (the Data section's row)
// the one sentence a missing backup says (cold test 15 C3): Review and publish, the Data section and the approve dialog
export const noBackupSaid = (box: string, envs: readonly string[]) => `${box} keeps no backup in ${andList([...envs])}: if its data is lost there, nothing can bring it back. Add a backup before it runs there.`;
export type Finding = { code: 'NoBackup'; box: string; envs: string[]; text: string; href: string };
export function backupFindings(svc: string, stores: readonly Store[] | null, env = ''): Finding[] {
  return (stores ?? []).flatMap((s): Finding[] => {
    const envs = (s.noBackupIn ?? []).filter((e) => !env || e === env);
    return envs.length ? [{ code: 'NoBackup', box: s.name, envs, href: addBackupHref(svc, s.name, envs[0]), text: noBackupSaid(s.name, envs) }] : [];
  });
}
// Where a box stands across its environments, worst first: Problem, Creating, Ready; '' when no report names it
export function liveWord(phases: readonly string[]): string {
  if (phases.includes('Failed')) return 'Problem';
  if (phases.some((p) => p === 'Provisioning' || p === 'Requested')) return 'Creating';
  if (phases.includes('Deleting')) return 'Deleting';
  return phases.includes('Ready') ? 'Ready' : '';
}
// cold test 15 C2: where a data block stands in one environment, the one rule its page, the service's Data section and
// header, and the builder's drawing all read: the version that has it does not run there yet (nd), else what its provider
// reports there (liveWord), else that it runs there with no report yet. Never "Can't tell" on one surface beside "Ready"
// or "not running here yet" on another.
export type BoxRun = { phase: 'Ready' | 'Creating' | 'Problem' | 'Deleting' | 'arrives' | 'unreported'; tone: Store['tone']; words: string };
const RUN_TONE: Record<string, Store['tone']> = { Ready: 'ok', Problem: 'err', Creating: 'wait', Deleting: 'wait' };
export function boxRun(env: string, phases: readonly string[], nd?: { version: string; added?: string } | null): BoxRun {
  if (nd) return { phase: 'arrives', tone: 'wait', words: `not in ${env || 'this environment'} yet (${arrivesWords(nd.version, nd.added)})` };
  const lw = liveWord(phases) as BoxRun['phase'] | '';
  return lw ? { phase: lw, tone: RUN_TONE[lw], words: lw } : { phase: 'unreported', tone: 'wait', words: NO_REPORT };
}
// How the builder's drawing says a block's BoxRun (cold test 15 C2): the plate's state and mark, its tooltip, the words on
// its kind line ('' once Ready, as a service that runs says nothing) and the live word its panel says, all from the one rule
export function runPlate(r: BoxRun): { state: 'ok' | 'attention' | 'unknown'; glyph?: string; stw: string; kl: string; live: string } {
  const said = r.words.charAt(0).toUpperCase() + r.words.slice(1);
  return { state: r.tone === 'ok' ? 'ok' : r.tone === 'err' ? 'attention' : 'unknown', glyph: r.tone === 'wait' ? '⧗' : undefined, stw: said, kl: r.phase === 'Ready' ? '' : r.words, live: r.phase === 'arrives' ? '' : r.words };
}
// a data block that runs where its provider has not reported it yet
export const NO_REPORT = 'no report yet';
// Where a box stands, from the lifecycle its Backups read: published and not delivered where it would run, else its
// backup policy and newest run
// boxWord: where a data box stands, from one record (unified audit round 1, U06, RC06): what its provider reports, else
// what its backups prove: a box whose newest backup succeeded runs, so it never reads Can't tell beside them; a newest
// backup that failed proves nothing, as storeStatus says 'last backup failed' for it (cold test 15 C2)
const PHASE_WORD: Record<string, [string, string]> = { Ready: ['ok', 'Ready'], Provisioning: ['wait', 'Creating'], Requested: ['wait', 'Creating'], Failed: ['err', 'Problem'], Deleting: ['wait', 'Deleting'] };
export function boxWord(phase: string, b: Backups | null): [tone: string, word: string] {
  return PHASE_WORD[phase] ?? (b?.runs?.[0]?.status === 'succeeded' ? ['ok', 'Running: its backups succeed'] : ['unknown', "Can't tell"]);
}
export function storeStatus(b: Backups | null, now = new Date()): Pick<Store, 'status' | 'tone'> {
  if (!b) return { status: '', tone: 'wait' }; // unread: unknown, never "no backup"
  const r = b.runs?.[0];
  if (b.notDelivered) return { status: `not in ${b.environment} yet (${arrivesWords(b.notDelivered.version, b.notDelivered.added)})`, tone: 'wait' };
  // the recovery record speaks first (cold test 11 B3): a box with its own write-ahead log is never "no backup"
  // cold test 12 C7: "no backup" only for a box whose offering says it keeps backups (x-pacto-restore); a cache that keeps
  // none says nothing about backups
  if (!b.policy) { const rv = recoveryOf(b.range, now); return rv.kind === 'moments' ? { status: rv.summary, tone: rv.empty ? 'wait' : 'ok' } : keepsNoBackup(b) ? { status: 'no backup', tone: 'warn' } : { status: '', tone: 'ok' }; }
  // a Back up now asked for is a run on its way (cold test 11 C10), never "no run yet"
  if (!r) return b.pending?.some((p) => p.type === 'backup') ? { status: 'backup asked for, not done yet', tone: 'wait' } : { status: 'no backup yet', tone: 'wait' };
  return r.status === 'succeeded' ? { status: `backed up ${localStamp(r.at)}`, tone: 'ok' } : { status: 'last backup failed', tone: 'err' };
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

// runTally (R6-11, RC51): a data box's backup runs as every surface counts them: the backups kept (the runs that succeeded)
// and the failures since the newest success, the newest first, so a later success supersedes the failure notes before it
// (a failed run, then a successful backup, reads no failure). Runs are listed newest first.
export function runTally(runs: readonly { status?: string; reason?: string; at?: string; taken?: string }[] | null | undefined): { kept: number; failed: number; lastFailed: { reason?: string } | null } {
  const rs = runs ?? [];
  const ok = rs.findIndex((r) => r.status === 'succeeded');
  const since = (ok < 0 ? rs : rs.slice(0, ok)).filter((r) => r.status === 'failed');
  return { kept: rs.filter((r) => r.status === 'succeeded').length, failed: since.length, lastFailed: since[0] ?? null };
}
