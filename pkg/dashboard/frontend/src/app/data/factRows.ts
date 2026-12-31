// One reader per row kind a fact answers (pkg/facts stageRow, decisionRow and the findings' rows): a page draws a fact's
// row through these, never with a split of its own, so a row format changes in one place.
import { keyName, parseDrill, svcOf, type AttItem } from './api/findings.ts';
import { toneOf, wordOf } from './states.ts';
import { detailHref } from '../kit/kit.ts';
import { seg } from './urlParams.ts';
import type { Fact, FactKnown, FactRow } from './fact.svelte.ts';
import type { components } from '../../lib/generated/schema';
import type { RuleWords, Target } from './api/delivery.ts';
import type { Tri } from './verdict.ts';
import type { Resolved } from './status.ts';
import type { PreviewTodo } from './previewTodo.ts';

// a reader takes a fact's row (opaque everywhere else: FactRow) or a key of the same shape a page already holds
type Row = FactRow | string;
const txt = (r: Row) => r as string;
// rowText: the row whole, as one key, label or href part, never cut (a cut is a reader of this module)
export const rowText = (r: FactRow): string => r as unknown as string;
// a count a row writes: absent, unknown, when the row writes no number there (RC60)
const num = (x: string | undefined) => (x == null || x.trim() === '' || !Number.isFinite(Number(x)) ? undefined : Number(x));

// a Stage row: "<service> <environment> (<namespace>/<name>)"
export const stageOfRow = (r0: Row) => {
  const r = txt(r0);
  const [svc = '', env = ''] = r.split(' ');
  return { svc, env };
};
// decisionKey: the one key of a decision (its operation, '<namespace>/<name>'), the first word of its served row: the
// attention model and Delivery key a decision by it, and decisionOfRow reads it back (attention.decide.fixture.test.ts
// holds the two to every demo fixture's served rows)
export const decisionKey = (ns: string, name: string): string => `${ns}/${name}`;
// a decision row: "<namespace>/<name> <service> <version or ?> <environment>"
export const decisionOfRow = (r0: Row) => {
  const r = txt(r0);
  const [op = '', svc = '', ver = '', env = ''] = r.split(' ');
  const at = op.indexOf('/');
  return { key: op, ns: at < 0 ? '' : op.slice(0, at), name: op.slice(at + 1), svc, ver: ver === '?' ? '' : ver, env };
};
// entityHref: the page of the entity a served key names, the one key -> page rule (#681), the client twin of
// pkg/dashboard/productview Entity: a service, a revision of it and an interface or adapter it publishes open the
// service's page, a target its own, a team teamHref (its one form), every other kind its page by its key. Every address
// built from a served key goes through here (an attention item's, a finding row's), so it writes a form the one resolver
// (data/api/entity.ts matchName over pkg/fleet matchEntityName) finds: entityLinks.resolve.test.ts and examples/demo
// TestEveryEntityLinkResolves hold both ends.
const ENTITY_PAGE: Record<string, string> = { service: 'svc', interface: 'svc', adapter: 'svc', external: 'ext', source: 'src', cluster: 'cl', offering: 'off', owner: 'team', domain: 'dom' };
// A key written as a subject (external:stripe, cluster:prod, as `pacto fleet get` names one) opens the same page as its key.
export const entityHref = (kind: string, key: string): string =>
  kind === 'target' ? '#/targets/' + key.split('/').map(seg).join('/')
  : kind === 'revision' ? entityHref('service', key.split('@')[0])
  // a service by its name (keyName: a domain-qualified key's last part), the address its page answers on (entity.ts canonical)
  : kind === 'service' ? detailHref('svc', keyName(key))
  : detailHref(ENTITY_PAGE[kind] ?? 'svc', key.startsWith(kind + ':') && kind !== 'owner' ? key.slice(kind.length + 1) : key);

// the page an item's name opens: its service's, else the entity it is about (an external system, a source, a team, a
// domain, a target), by the one key -> page rule (entityHref), so Home's rows, the queue and entity pages link a name
// the same way and the address resolves to what the item names (#681)
export const itemHref = (it: AttItem) => {
  const svc = it.service || it.entity?.parentService;
  return svc ? entityHref('service', svc) : it.entity?.key ? entityHref(it.entity.kind, it.entity.key) : detailHref('svc', svcOf(it) ?? '');
};
// a finding row: "<kind>:<key> <code> <reason>"; a service's finding names its service by name
export const findingOfRow = (r0: Row) => {
  const r = txt(r0);
  const sp = r.indexOf(' '), ent = sp < 0 ? r : r.slice(0, sp), rest = sp < 0 ? '' : r.slice(sp + 1);
  const at = ent.indexOf(':'), kind = ent.slice(0, at), key = ent.slice(at + 1);
  const cs = rest.indexOf(' ');
  const name = ['service', 'target', 'revision'].includes(kind) ? keyName(key) : key.slice(key.indexOf(':') + 1);
  // the entity's own page, by the one key -> page rule (#681: a target's finding opened #/services/<namespace/kind/name>)
  return { kind, key, name, href: entityHref(kind, key), code: cs < 0 ? rest : rest.slice(0, cs), why: cs < 0 ? '' : rest.slice(cs + 1) };
};
// a gate row of ladder.checks (pkg/facts ladderGateRow): its fields as a query string, every one written
export const gateOfRow = (row0: Row) => {
  const row = txt(row0);
  const v = new URLSearchParams(row);
  const s = (k: string) => v.get(k) ?? '';
  // a count the row does not write (or writes as no number) is absent, unknown, never 0 (RC60)
  const n = (k: string) => num(v.get(k) ?? undefined);
  // threshold: the gate's figures as the server's fields (pkg/facts GateThreshold, RC10), absent when it declares none
  return { type: s('type'), state: s('state'), rule: s('rule') as unknown as RuleWords, stages: n('stages'), holds: n('holds'), platform: s('platform') === 'true', group: s('group'), ...(v.get('block') ? { block: s('block') } : {}),
    ...(v.get('threshold') ? { threshold: JSON.parse(s('threshold')) as components['schemas']['Facts.GateThreshold'] } : {}) };
};
// an entity row: its key (an offering's, a golden path's, a found release's), and the name its last part gives
export const entityOfRow = (r0: Row) => { const r = txt(r0); return { key: r, name: r.slice(r.lastIndexOf('/') + 1).replace(/^offering:/, '') }; };
// a bundled offering row of golden.bundled: "<offering> via <dependency>"
export const bundleOfRow = (r0: Row) => {
  const r = txt(r0);
  const at = r.indexOf(' via ');
  return at < 0 ? { offering: r, dep: r } : { offering: r.slice(0, at), dep: r.slice(at + 5) };
};
// a row keyed by its first word: "<key> <words…>" (a starter group and its label, a draft id and its kind and name)
export const keyedRow = (r0: Row) => {
  const r = txt(r0);
  const sp = r.indexOf(' ');
  return sp < 0 ? { key: r, rest: '' } : { key: r.slice(0, sp), rest: r.slice(sp + 1) };
};
// todoKeyOfRow: the attention item a served To do row names (RC02), by its part: a decision by its operation (its first
// word), a Fix by its drill key (fix:<row>), a review by its own key (ladder:, preview:, review:ci) or its draft id
export const todoKeyOfRow = (group: 'decide' | 'fix' | 'review', r: Row): string => {
  const k = keyedRow(r).key;
  return group === 'fix' ? `fix:${txt(r)}` : group === 'decide' || /^(ladder|preview|review):/.test(k) ? k : `draft:${k}`;
};
// rowKeys: the first word of every row of the facts given, once all of them are known (null until then): the set a
// drawing keeps its items to (a membership, never a list of its own)
export const rowKeys = (...fs: Fact[]): Set<string> | null => (fs.every((f): f is FactKnown => f.state === 'known') ? new Set(fs.flatMap((f) => f.rows.map((r) => keyedRow(r).key))) : null);
// an advisory row of security.advisories (pkg/facts advisoryRows): its fields as a query string, every one the security
// lens draws (RC12: no page dresses an advisory from the overview's first 100); a count it does not write is unknown
export const advisoryOfRow = (r: Row) => {
  const v = new URLSearchParams(txt(r));
  return { id: v.get('id') ?? '', package: v.get('package') ?? '', severity: v.get('severity') || 'unknown', services: num(v.get('services') ?? undefined), production: num(v.get('production') ?? undefined), productionKnown: v.get('productionKnown') === 'true' };
};
// an exception row of security.exceptions and security.expiringSoon (pkg/facts exceptionRows): its fields as a query
// string, every one a reader draws (when it expires, who signed it, why)
export const exceptionOfRow = (r: Row) => {
  const v = new URLSearchParams(txt(r));
  return { svc: v.get('service') ?? '', id: v.get('id') ?? '', version: v.get('version') ?? '', expires: v.get('expires') ?? '', signer: v.get('signer') ?? '', reason: v.get('reason') ?? '' };
};
// a draft row of drafts.pending and drafts.review: "<id> <kind> <name>"
export const draftOfRow = (r0: Row) => {
  const r = txt(r0);
  const { key, rest } = keyedRow(r), sp = rest.indexOf(' ');
  return { id: key, kind: sp < 0 ? rest : rest.slice(0, sp), name: sp < 0 ? '' : rest.slice(sp + 1) };
};
// a claim row of service.claims: "<offering>\t<phase>\t<tone>\t<word>"
export const claimOfRow = (r0: Row) => {
  const r = txt(r0);
  const [offering = '', phase = '', tone = '', word = ''] = r.split('\t');
  return { offering, phase, tone, word };
};
// a version row of service.versionStates: "<version>\t<state>\t<environments, comma-separated>"
export const versionOfRow = (r0: Row) => {
  const r = txt(r0);
  const [v = '', state = '', envs = ''] = r.split('\t');
  return { v, state, envs: envs ? envs.split(',') : [] };
};
// an accepted break row of contract.acceptedBreaks: "<consumer and provider>@<version>"
export const breakOfRow = (r0: Row) => {
  const r = txt(r0);
  const at = r.lastIndexOf('@');
  return at < 0 ? { who: r, version: '' } : { who: r.slice(0, at), version: r.slice(at + 1) };
};
// a target row (a target key, "<cluster uid>/<namespace>/<kind>/<name>"): its name and the page it opens
// a path row (a repository's "<host>/<owner>/<name>", a target key): its parts, each URI-encoded, for the page it opens
export const pathOfRow = (r: Row) => txt(r).split('/').map(encodeURIComponent).join('/');
export const targetOfRow = (k0: Row) => { const k = txt(k0); return { key: k, name: keyName(k), href: entityHref('target', k) }; };
// a counted row: "<label>: <count>" (a licence and the packages that carry it)
export const countedRow = (r0: Row) => {
  const r = txt(r0);
  const at = r.lastIndexOf(': ');
  // a row with no count, or one that is no number, says none: unknown, never 0 (RC60)
  return at < 0 ? { id: r, n: undefined } : { id: r.slice(0, at), n: num(r.slice(at + 2)) };
};
// a validation finding row: "<severity> <code> <message>"
export const checkedRow = (r0: Row) => {
  const r = txt(r0);
  const a = r.indexOf(' '), b = a < 0 ? -1 : r.indexOf(' ', a + 1);
  return { severity: a < 0 ? r : r.slice(0, a), code: a < 0 ? '' : b < 0 ? r.slice(a + 1) : r.slice(a + 1, b), message: b < 0 ? '' : r.slice(b + 1) };
};
// a caller row of service.callers and external.callers (pkg/facts callerRow): its fields as a query string, name first,
// and how a reader sees it, served with it (RC10: no page dresses a caller from a read of its own): the route it calls
// through, whether a contract declares the call, a source observed it or both, its compliance tone (inferred when Pacto
// only inferred it, unknown when unread), its business domain and the range its contract accepts
// href: the caller's page, by the fleet key the row carries when its name is a label (an inferred workload's), else its name
export type Caller = { name: string; href: string; how: string; state: string; recon?: 'both' | 'declared' | 'observed'; domain?: string; compatibility?: string; inferred: boolean };
export const callerOfRow = (r: Row): Caller => {
  const v = new URLSearchParams(txt(r)), route = v.get('route') ?? '', inferred = v.get('inferred') === 'true';
  return { name: v.get('name') ?? '', href: detailHref('svc', v.get('key') || (v.get('name') ?? '')), how: route ? `route ${route}` : '', state: inferred ? 'inferred' : toneOf('compliance.status', v.get('status')), inferred,
    ...(v.get('recon') ? { recon: v.get('recon') as Caller['recon'] } : {}), ...(v.get('domain') ? { domain: v.get('domain')! } : {}), ...(v.get('compatibility') ? { compatibility: v.get('compatibility')! } : {}) };
};
// asksPersonOfRow: whether a step.evaluation record (query-encoded, gate=<type>:<result> per gate) asks a person on this
// Stage: a person gate this Stage runs (any result but nothere). R17-03: a chip's "goes on its own" mark is this record's,
// never a level the client reads off the Stage rows
export const stepFoundOfRow = (r0: Row): boolean => new URLSearchParams(txt(r0)).get('found') === 'true';
export const asksPersonOfRow = (r0: Row): boolean => new URLSearchParams(txt(r0)).getAll('gate').some((g) => g.startsWith('person:') && g !== 'person:nothere');
// a status row of status.perEnv: "<env>: published=OK delivered=Problem observed=Unknown conformant=OK version=1.2.0" (data/status.ts
// words it); version: what runs there, newest first, the one read service.versionStates names (R17-02, rule 7), '' when none
export function resolvedOf(row0: Row): Resolved {
  const [env, rest = ''] = txt(row0).split(': ');
  const part = (k: string): Tri => wordOf('status.part', new RegExp(`\\b${k}=(\\w+)`).exec(rest)?.[1], "Can't tell") as Tri;
  return { env, published: part('published'), approved: part('approved'), delivered: part('delivered'), observed: part('observed'), conformant: part('conformant'), running: (/\bversion=(\S+)/.exec(rest)?.[1] ?? '').split(',').join(', ') };
}
// a preview row of todo.review: "preview:<environment> <ready> <seconds left> <service> <from>"; null for a row of anything
// else. Seconds left the row does not write (or writes as no number) are unknown, never 0, which reads as expired now
export const previewOfRow = (r0: Row): PreviewTodo | null => {
  const [k = '', ready = '', ttl = '', service = '', from = ''] = txt(r0).split(' ');
  return k.startsWith('preview:') ? { name: k.slice('preview:'.length), service, from, ready: ready === 'true', ttlLeft: num(ttl) } : null;
};
// a row of todo.review: the installation ladder proposal ("ladder:<digest>"), a preview, the CI step ("review:ci"), the
// services found running to declare ("review:found <n>", "review:found 1 <key> <name>" for the only one) or a draft
export const reviewOfRow = (r0: Row) => {
  const { key } = keyedRow(r0), preview = previewOfRow(r0);
  return key.startsWith('ladder:') ? { type: 'ladder' as const, key } : preview ? { type: 'preview' as const, key, preview } : key === 'review:ci' ? { type: 'ci' as const, key } : key === 'review:found' ? { type: 'found' as const, key, ...foundOfRow(r0) } : { type: 'draft' as const, key, ...draftOfRow(r0) };
};
// the found-running row of todo.review: how many services, and the one it names when it is the only one; a count it does
// not write is unknown, never 0
export const foundOfRow = (r0: Row) => {
  const [, n = '', key = '', name = ''] = txt(r0).split(' ');
  return { n: num(n), svcKey: key, name: name || key };
};
// a row of todo.fix: the finding's drill key "<kind>:<a>[:<b>]", an entity's ("ent:<kind>:<service, URI-encoded>") naming its service last
export const fixOfRow = (r0: Row) => {
  const key = txt(r0), d = parseDrill(key);
  return { key, svc: d.ent ? d.ent.key : d.svc };
};
// a referrer row of registry.referrers: "<kind> <digest>"
export const referrerOfRow = (r0: Row) => {
  const [kind = '', digest = ''] = txt(r0).split(' ');
  return { kind, digest };
};
// a problem row of services.problem, security.carriers or findings.unowned: a finding row or a service key; the service it names
export const problemOfRow = (r0: Row) => {
  const r = txt(r0);
  return { key: r, name: r.includes(' ') ? findingOfRow(r).name : keyName(r) };
};
// an entity key row "<kind>:<name>" (an external system's): its key and the name after its kind
export const kindKeyOfRow = (r0: Row) => {
  const r = txt(r0);
  return { key: r, name: r.slice(r.indexOf(':') + 1) };
};
// a permission row of person.may (pkg/facts MayOf): its fields as a query string
export const mayOfRow = (r: Row) => {
  const q = new URLSearchParams(txt(r));
  return { allowed: q.get('allowed') === 'true', ask: q.get('ask') ?? '', who: q.get('who') ?? '', why: q.get('why') ?? '', na: q.get('na') ?? '' };
};
// a service key row (a service's or a target's key, its name its last part): its key and that name
export const svcKeyOfRow = (r0: Row) => {
  const r = txt(r0);
  return { key: r, name: keyName(r) };
};
// a message row (a backup's failure): its sentence without the closing stop, for a page to quote inside its own sentence
export const messageOfRow = (r: Row) => txt(r).replace(/[.\s]+$/, '');
// a placement row of service.placements (pkg/facts servicePlacements): "<environment>\t<namespace>\t<cluster>\t<first target
// key>\t<targets>\t<not compliant>\t<warnings>\t<unknown>", the namespace only when no environment is reported
export const placementOfRow = (r: Row) => {
  const [env = '', ns = '', cluster = '', key = '', n, nc, warn, unk] = txt(r).split('\t');
  return { env, ns, cluster, key, n: num(n), c: { NonCompliant: num(nc), Warning: num(warn), Unknown: num(unk) } };
};
// an observed environment row of service.environmentsObserved: "<environment>\t<worst state of its targets>\t<that target's key>"
export const observedOfRow = (r: Row) => {
  const [env = '', comp = '', key = ''] = txt(r).split('\t');
  return { env, comp: comp || 'Unknown', key, ns: key.split('/')[1] ?? '' };
};
// callersOf: the callers a caller fact serves (the page of rows its answer holds, as rowKeys reads one); null while it is read
// or when Pacto cannot tell (never no caller)
export const callersOf = (f: Fact | null | undefined): Caller[] | null => (f?.state === 'known' ? f.rows.map(callerOfRow) : null);

// agentAutonomyOfRow: one agents.autonomy row (pkg/facts agentsAutonomy: "<agent>\t<environment>\t<level>", the environment
// and level empty for an agent with no Stage yet)
export const agentAutonomyOfRow = (r: FactRow): { agent: string; env: string; level: string } => { const [agent = '', env = '', level = ''] = rowText(r).split('\t'); return { agent, env, level }; };

// placesOf (dlv-large, one figure one place): an environment's places as every drawing of them counts them, the one
// population of the served delivery.targets fact. One place per row of the fact, marked by the state of the target read
// that stands for it (Target.at), unknown where none does; the rows past the fact's page are places too, unread. So a
// station's figure, its dots and the state words over them count one population (views/delivery/EnvDots), never the fact beside the
// target read. null until the fact is known.
export function placesOf(f: Fact, ts: readonly Target[]): Target[] | null {
  if (f.state !== 'known') return null;
  const by = new Map(ts.flatMap((t) => (t.at ?? []).map((a) => [a, t] as const)));
  const unread = (name: string): Target => ({ name, group: 'not read', st: 'unknown', why: wordOf('target.state', 'unknown') });
  const out = f.rows.map((r) => { const k = rowText(r); const t = by.get(k); return t ? { ...t, name: k, at: [k] } : unread(k); });
  for (let i = out.length; i < f.total; i++) out.push(unread(`place ${i + 1}`));
  return out;
}
