// The routes that arrive with other stories (#600, phase M10): Build (its map, Code mode, the create flow, the registry
// and the environments), the first-run page, Settings, a vulnerability and a repository. Each page draws the
// frame and what the API answers today; every control the API cannot back yet shows the arrives-with block, which names
// the story that brings it in product words. Nothing is seeded: a read that fails leaves its figure unknown.
import { validName } from '../../kit/validation.ts';
import { servicesQ } from '../population.ts';
import { PLATFORM } from '../../../lib/session.svelte.ts';
import { possessive } from '../../kit/words.ts';
import { W } from '../../kit/words.ts';
import { refusalOf } from '../errors.ts';
import { refusalLine } from '../refusal.ts';
import { sigOf, DRAWN_AS, NEW_LADDER, gateName, publishedSaid, BUILD_GOALS } from '../../kit/vocab.ts';
import { api, isServiceDetail } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { readAuditAbout } from './audit.ts';
import { cached, soft } from '../core.ts';
import { sameName, exists, nameKey } from '../names.ts';
import { readTeams, readClusters, readEnvironments, clusterJoined } from './fleet.ts';
import { parseYaml } from '../../yaml.ts';
import { plural } from '../../kit/kit.ts';
import { graphOf, gateHoldsOf, clusterLabels, toYaml, type ClusterLabels, type Rung, type Ladder, type Gate } from './delivery.ts';
import { catalog, catalogWithFacts, foundOfferings, type Catalog, type FoundCatalog, type Off } from './offerings.ts';
import { foundHome, foundSaid } from '../flows/found.ts';
import type { Route } from '../../router.ts';
import { famLabel, type Iface } from './canonical.ts';
import { resolve, detail, audAbout, sourceAvailable } from './entity.ts';
import { is, toneOf } from '../states.ts';
import { readAffected, readVGates, vulnRuleWords, vexOf } from './vulns.ts';
import type { RepositoryEntityDetail, RevisionEntityDetail } from '../../../lib/api.ts';
import { versionOf, type SetDecl } from './settings.ts';
import { actions } from '../../kit/acting.ts';
// ponytail: the starter catalog index ships with the UI at Pacto's version; a read replaces it once catalogs are blocks (515-S14)
// @ts-expect-error — a raw import has no declaration file
import starterSrc from '../../../../../../../catalog/starter/catalog.yaml?raw';
import BLOCK_STARTS from '../../../lib/generated/block-starts.json';
import { send } from '../write.ts';
import * as drafts from '../draftStore.ts';
import { patchDoc } from '../flows/mapPatch.ts';

// The Argo CD Applications and Flux objects that declare a step (the impact gate or delivery from the signed OCI bundle).
export type Adopt = components['schemas']['AdoptionPage'] | null;

// The create goals and steps: the same words, each goal a kind of block. Each goal starts behind one of Build's three
// doors (BUILD_GOALS): the words stay so the palette and old links find them, and every one lands on its door.
export const CF_GOALS: [goal: string, label: string, what: string, kind: string][] = [
  ['service', 'Create a service', 'a new service from a golden path or from scratch, with its contract from the start', 'service'],
  ['offer', 'Offer to teams', 'a database, bucket, queue or route teams can request', 'offering'],
  ['environment', W.newEnvironment, 'a place services run, like staging, with its place in the order', 'environment'],
  ['ladder', 'Add a ladder', 'an order environments promote through, and which services follow it', 'ladder'],
  ['gate', 'Control promotions', 'rules a change must pass before it reaches an environment', 'policy'],
  ['golden-path', 'Save as a golden path', 'a ready service new ones start from, with the offerings it needs', 'golden-path'],
  ['agent', 'Let agents act', 'what agents may read or do, and who approves', 'agent-access'],
  ['source', 'Connect a data source', 'a cluster, registry, CI or delivery system Pacto reads', 'source'],
  // a cluster joins the platform where Stages run: the platform door's (unified audit round 1, U42)
  ['cluster', 'Add a cluster', 'a cluster that joins the hub, where Stages run', 'cluster'],
  // every other kind of the catalog has its one entry here too (#600 M15l D3); each starts by importing it
  ['interface', 'Add an interface', 'what services ask for, the same on every platform, imported exactly as published', 'interface'],
  ['adapter', 'Add an adapter', 'how this platform implements an interface, imported exactly as published', 'adapter'],
  ['producer', 'Install a producer', 'a Crossplane package that creates the resources behind offerings', 'producer'],
  ['catalog', 'Import a catalog', "another installation's signed catalog of offerings and golden paths", 'catalog'],
];
// Where a goal starts: its door's page with the goal's state, or the four steps (CF_FLOWS) behind the catalog and the platform
export const CF_FLOWS = ['offer', 'golden-path', 'agent'];
export const cfGoalHref = (k: string) => BUILD_GOALS[k]?.[1] ?? cfHref(k, 1);
export const CF_STEPS = ['What', 'Choices', 'Where and who', 'Review and publish'];
// R9-25 (RC67): each step is named by what it collects for the object built: a golden path's second step asks its version and its third only who owns
// the services it starts (it is offered everywhere its template is), so it is never called "Where and who"
export const cfSteps = (goal: string): string[] => (goal === 'golden-path' ? ['What', 'Version', 'Who owns it', 'Review and publish'] : CF_STEPS);
// R9-25 (RC67): where the Found tab's starts were found, from the source of each kind: an offering's in the clusters (the
// releases that run), a golden path's in the portals Pacto reads (a Backstage catalog), never "in your clusters"
export const cfFoundWhere = (goal: string) => (goal === 'golden-path' ? 'in your portals' : 'in your clusters');
// extra carries an edit's target and the page it returns to (?edit=<name>&back=#/...), never kept anywhere else
// R12-28 (RC52): only the four-step goals (CF_FLOWS) live at #/build/new; any other goal is its door's address (BUILD_GOALS),
// never an old address the router moves under the old-address notice (Import a catalog opened #/build/new?goal=catalog)
export const cfHref = (goal: string, step: number | string, extra: Record<string, string> = {}) => !CF_FLOWS.includes(goal) ? (BUILD_GOALS[goal]?.[1] ?? '#/build') : '#/build/new?' + new URLSearchParams({ goal, step: String(step), ...Object.fromEntries(Object.entries(extra).filter(([, v]) => v)) }).toString();
// The stored draft of a create flow, for the edit the address names: the same edit keeps it, another edit starts from
// that name alone, and a new flow never inherits an edit (#600 M15l).
export function cfDraftFor<T extends { edit?: string; name?: string }>(stored: T, edit: string): Partial<T> {
  if ((stored.edit ?? '') === edit) return stored;
  return (edit ? { name: edit, edit } : {}) as Partial<T>;
}
// Accept what Pacto found (#600 M15l D1): one accept path per kind. A found offering (a Crossplane XRD the cluster runs) is
// offered on its Build page, behind The catalog door, in the Declare drawer ?accept=1 opens (unified audit round 1, U42);
// a found template is the create flow's Found pick with the item picked, then its review
export const offerAcceptHref = (name: string) => `#/build/offer/${encodeURIComponent(name)}?accept=1`;
export const cfAcceptHref = (goal: 'offer' | 'golden-path', name: string) => (goal === 'offer' ? offerAcceptHref(name) : cfHref(goal, 1) + '&use=' + encodeURIComponent(name));
export const goalOf = (q: URLSearchParams) => CF_GOALS.find((g) => g[0] === q.get('goal') && CF_FLOWS.includes(g[0]));
export { NEW_LADDER };
// the step a create route shows: 1 to 4, anything else is the first
export const stepOf = (q: URLSearchParams) => Math.max(1, Math.min(4, Number(q.get('step')) || 1));

// From GitOps to OCIOps, the comparison: product copy, no data.
export const OCIOPS: [what: string, git: string, oci: string][] = [
  ['Source of truth', 'a Git repository', 'your OCI registry'], ['Change', 'a commit or pull request', 'a signed publish through the gate'],
  ['Review', 'pull request review', 'impact preview and approval in Delivery'], ['History', 'git log', 'signed OCI history with referrers'],
  ['Rollback', 'git revert', 'promote a previous signed version'], ['Access', 'Git write tokens', 'registry read and signed records; Pacto never needs Git write'],
];

// The create flow for the two kinds the kernel plans today (#600, M10b): an offering and a golden path. A pick is where
// the draft starts, exactly as POST /api/block/plan takes it: an inferred offering or template Pacto found, a running
// release wrapped as it runs, or a reference you point to. Nothing here invents a choice the API did not list. What Pacto
// inferred (src 'found', key: its fleet key) is declared through the one Declare dialog, never the four steps.
// href (R13-32): a found item whose one flow is a page of its own (an XRD's accept), which its card opens instead of a pick
export type CfPick = { src: 'found' | 'run' | 'own' | 'starter' | 'iface'; id: string; title: string; says: string; tag: string; start: Record<string, unknown>; params: string[]; key?: string; href?: string };
// From an interface (#600 M16 phase 13b-2): ifaceRef is the interface the offering implements, pinned by digest, and
// adapters the adapter each environment binds ('' every environment, then one per environment that overrides it)
// avail: the environments step 3 made it available in, by name, for the review; availEdits: those edits by environment id,
// kept in this draft and published in the same Review as a platform map change (R7-09, data/builder/avail.ts)
export type CfDraft = { goal: string; tab: 'found' | 'starter' | 'own' | 'iface'; pick: CfPick | null; name: string; version: string; owner: string; ownRef: string; ownMode?: '' | 'have' | 'build'; tried?: Record<number, boolean>; ifaceRef?: string; adapters?: Record<string, string>; avail?: string[]; adapterValues?: Record<string, string>; availEdits?: Record<string, string[]> };
// A unit that runs and nobody declared: an inferred service's group, as the cluster groups its workloads. kind says how
// Pacto wraps it (a Helm release, or the objects of a labelled group); found marks the units Found in your clusters lists.
export type Release = { cluster: string; ns: string; name: string; kind: 'helm' | 'objects'; found: boolean };
export const CF_KINDS = ['offer', 'golden-path'];
export const cfKind = (goal: string) => (goal === 'offer' ? 'offering' : 'golden-path');
export const cfNew = (goal: string): CfDraft => ({ goal, tab: 'found', pick: null, name: '', version: '0.1.0', owner: '', ownRef: '', tried: {} });
// the create flow's draft, one per goal, in the one draft store (round 3 M4): publishing what it names clears it
export function cfLoad(goal: string): CfDraft {
  const d = drafts.read<CfDraft>('wizard', goal)?.value;
  return d?.goal === goal ? { ...cfNew(goal), ...d } : cfNew(goal);
}
// R9-10 (RC46): the create flow's draft is keyed to its source, the start it builds from (run:postgresql): a pick of another
// source starts a new draft (cfRepick), and the store never carries the old one's ask or proposal onto it
export const cfSource = (d: Pick<CfDraft, 'pick'>) => (d.pick ? `${d.pick.src}:${d.pick.id}` : '');
// RC46 (R11-07): the empty start is the draft's blank, so a first save of the form as it opened (a step's address visited,
// nothing typed) keeps no draft; cfKept says whether one is kept, so a page saves its edits only once the person input one
export const cfSave = (d: CfDraft) => { drafts.save('wizard', d.goal, d, { base: { rev: '' }, source: cfSource(d), blank: cfNew(d.goal) }); };
export const cfKept = (goal: string) => !!drafts.read('wizard', goal);
// cfRepick: the draft once it is picked. The same source keeps every choice; another source is a new draft that keeps only
// what the person chose apart from the source (the tab they picked in, the owner team): never the old source's adapter,
// version, values, environments or name hint. was: the draft it replaced, offered back (Undo) when it held choices.
export function cfRepick(d: CfDraft, it: CfPick, keepName = false): { d: CfDraft; was: CfDraft | null } {
  const name = keepName && d.name ? d.name : it.id.toLowerCase().replace(/[^a-z0-9-]/g, '-').replace(/^-+|-+$/g, '').slice(0, 63);
  if (!d.pick || cfSource(d) === cfSource({ pick: it })) return { d: { ...d, pick: it, name }, was: null };
  return { d: { ...cfNew(d.goal), tab: d.tab, owner: d.owner, pick: it, name }, was: d };
}

// What the create flow's Found tab offers to start from: the releases that run (an offering), or the templates a catalog
// holds (a golden path).
// cfPickKey (R14-11, RC98): the one identity of a create-flow pick, which every keyed list of the wizards keys by: its kind
// of start, the found entity or its name, and what it starts from. Two XRDs both start from {} (each opens its own accept
// flow), so the start alone is no identity: keying by it crashed the offer wizard (each_key_duplicate)
export const cfPickKey = (it: Pick<CfPick, 'src' | 'id' | 'key' | 'start'>): string => `${it.src}|${it.key ?? it.id}|${JSON.stringify(it.start)}`;
// uniquePicks: the picks once each by cfPickKey, the first kept (a release and a found entity Pacto read twice merge on read)
export const uniquePicks = (xs: readonly CfPick[]): CfPick[] => { const seen = new Set<string>(); return xs.filter((x) => { const k = cfPickKey(x); return !seen.has(k) && !!seen.add(k); }); };
export function cfFound(goal: string, cat: FoundCatalog | null, running: Release[] = []): CfPick[] {
  return uniquePicks(cfFoundAll(goal, cat, running));
}
function cfFoundAll(goal: string, cat: FoundCatalog | null, running: Release[]): CfPick[] {
  if (!cat) return [];
  // an offering Pacto found (an XRD) is brought in from The catalog alone (U42: one place, one accept path); the create
  // flow's Found lists the releases that run, which it wraps
  // R13-32 (RC37): the Found tab lists every found kind an offering comes from: the releases that run (wrapped here) and the
  // kinds a producer defines (XRDs), each opening its one accept flow (foundHome), the same rows The catalog lists
  if (goal === 'offer') return uniquePicks([
    ...running.filter((r) => r.found).map((r) => ({ ...cfRunPick(r), says: `${r.kind === 'helm' ? 'Helm release' : 'Kubernetes objects'} ${r.name} in ${r.ns}`, tag: 'running' })), // R8-36: the tag says running, once
    ...cat.offerings.filter((o) => o.prov === 'inferred' && o.xrd).map((o): CfPick => ({ src: 'found', key: o.key, id: o.n, title: o.n, says: foundSaid(o), tag: 'XRD', start: {}, params: [], href: foundHome('offering', o.n) })),
  ]);
  // a template's card says what a new service gets and names the portal it was found in (its source, "Backstage (host)")
  return cat.golden.filter((g) => g.prov === 'inferred' && g.acceptable).map((g): CfPick => ({ src: 'found', key: g.key, id: g.n, title: g.n, says: 'a ready repository with a contract and CI', tag: g.pub ? g.pub.split(' (')[0] : 'inferred', start: { inferred: g.key.replace(/^template:/, '') }, params: [] }));
}
// The starter catalog Pacto ships beside each release (catalog/starter/catalog.yaml): its offerings and templates, which a
// catalog start copies into your registry, by digest, from the signed pack at this Pacto's version.
export type Starter = { name: string; kind: 'offering' | 'template'; version: string };
export const STARTER: Starter[] = [...(starterSrc as string).matchAll(/\{name: ([a-z0-9-]+), kind: (offering|template), path: [^,}]+, version: ([0-9.]+)\}/g)].map((m) => ({ name: m[1], kind: m[2] as Starter['kind'], version: m[3] }));
// The starter catalog's own name (its pack's name: line), the catalog an offering copied from it was imported from, and
// how a page names it. A platform's own offering of a starter's name wins: its page says it replaces the starter one.
export const STARTER_CATALOG = (starterSrc as string).match(/^name: ([a-z0-9-]+)$/m)?.[1] ?? 'starter-catalog';
export const STARTER_LABEL = 'Pacto starter catalog';
export const fromStarter = (o: Pick<Off, 'from'>) => !!o.from?.includes(STARTER_CATALOG);
// (one from the starter catalog says so in its chip, PubChip, so it needs no note)
export function starterNote(o: Pick<Off, 'n' | 'from' | 'prov'>): string {
  return !fromStarter(o) && o.prov === 'declared' && STARTER.some((x) => x.kind === 'offering' && x.name === o.n) ? `Your platform's own ${o.n}: it replaces the ${possessive(STARTER_LABEL)} ${o.n}.` : '';
}
// What runs behind each starter offering, the STARTER src: the producer its Crossplane package composes
// (catalog/starter/crossplane/<name>), product copy a palette tile's title names
export const STARTER_SRC: Record<string, string> = {
  gateway: 'Gateway API', 'http-route': 'Envoy Gateway', 'grpc-route': 'Gateway API', certificate: 'cert-manager', 'dns-record': 'external-dns', 'oidc-auth': 'Dex',
  postgresql: 'CloudNativePG or AWS RDS through Crossplane, per environment', vcluster: 'vcluster chart', 'secrets-store': 'External Secrets Operator',
  cache: 'Valkey operator', 'agent-sandbox': 'kubernetes-sigs/agent-sandbox', observability: 'OpenTelemetry Operator',
  backup: 'Velero with CSI snapshots, or the database\'s own backup', model: 'KServe + vLLM, or an AI gateway to Anthropic, OpenAI or Bedrock',
  pacto: 'Pacto Helm chart, by digest', bucket: 'SeaweedFS', queue: 'NATS JetStream',
};
// From an interface: each interface the catalog holds with an adapter, as a card; an offering built on it is the same
// thing on every platform, with the adapter each environment binds picked in Where can teams use it.
// audit r3 W39: each interface card says what sets it apart (its adapters here and who offers it), never one sentence
// repeated with only the name changed
const tail = (a: string) => a.slice(a.lastIndexOf('/') + 1);
export const ifaceSays = (i: Pick<Iface, 'adapters' | 'offerings'>) => `adapters here: ${i.adapters.slice(0, 2).map(tail).join(', ')}${i.adapters.length > 2 ? ', …' : ''}; ${i.offerings.length ? `offered as ${i.offerings.slice(0, 2).join(', ')}${i.offerings.length > 2 ? ', …' : ''}` : 'not offered yet'}`;
export const cfIfaces = (ifaces: readonly Iface[] | null): CfPick[] => uniqueBy((ifaces ?? []).filter((i) => i.adapters.length).map((i) => ({
  src: 'iface', id: i.n, title: `${i.n}${i.v ? ' ' + i.v : ''}`, says: ifaceSays(i), tag: [i.cat, famLabel(i.fam)].filter(Boolean).join(' · ') || 'interface', start: {}, params: [],
} as CfPick)));
// uniqueBy: the cards of a list keyed by id (interfaces, starters), each id once (R14-11, RC98)
const uniqueBy = (xs: CfPick[]): CfPick[] => xs.filter((x, i) => xs.findIndex((y) => y.id === x.id) === i);
// A create wizard lists only the choices its own review accepts (builder round 9, B4): each tab of step 1 is the start
// its pick plans, and a tab whose start the kind's planner does not take (block.KindSpec.Starts, mirrored in
// block-starts.json by pkg/dashboard TestBlockStartsMirror) is never offered. '' is an edit of the kind's own fields
// (From an interface: implements and its adapters), which every planner of the kind takes.
export type CfTab = CfDraft['tab'];
const CF_TAB_START: Record<string, Partial<Record<CfTab, string>>> = {
  offer: { found: 'inferred', starter: 'catalog', iface: '', own: 'wrap' },
  'golden-path': { found: 'inferred', starter: 'catalog', own: 'inferred' },
};
const takes = (goal: string, start: string) => ((BLOCK_STARTS as Record<string, string[]>)[cfKind(goal)] ?? []).includes(start);
export const cfTabs = (goal: string): CfTab[] => (['found', 'starter', 'iface', 'own'] as const).filter((t) => { const s = CF_TAB_START[goal]?.[t]; return s === '' || (!!s && takes(goal, s)); });
export const cfStarters = (goal: string): CfPick[] => !cfTabs(goal).includes('starter') ? [] : uniqueBy(STARTER.filter((x) => x.kind === (goal === 'offer' ? 'offering' : 'template')).map((x) => ({
  src: 'starter', id: x.name, title: x.name, says: `in the starter catalog Pacto ships (${x.name} ${x.version}); planning copies the catalog into your registry`, tag: 'starter catalog', start: { catalog: '' }, params: [],
} as CfPick)));
// A template you point to, as <namespace>/<name> (the golden-path Your own tab; an offering's Your own is cfChartPick).
export const cfOwnPick = (ref: string): CfPick => ({ src: 'own', id: ref.split(/[/:@]/).filter(Boolean).slice(-1)[0] || ref, title: ref, says: 'a template you point to', tag: 'your own', start: { inferred: ref }, params: [] });
// The "I have a chart": where a Helm chart lives, as repo/name:version or oci://host/path/name:version, read
// into the kernel's helm wrap (chart, chartVersion, repository). This only reads the words: whether the chart exists and
// comes from a trusted source is the plan's answer. A version is required: Pacto never follows latest.
export function cfChartPick(ref: string): CfPick | { code: string; message: string } {
  const r = ref.trim();
  const m = r.match(/^((?:oci:\/\/)?[^\s:@]+)\/([a-z0-9][a-z0-9._-]*)(?::v?([\w.+-]+))?$/i);
  if (!m) return { code: 'OfferingWithoutProducer', message: `Pacto cannot read a chart in ${r}: write the repository and the name, for example bitnami/redis:19.0.1, or an oci:// address.` };
  const [, repository, chart, chartVersion] = m;
  if (!chartVersion || !/^[0-9]/.test(chartVersion)) return { code: 'ProducerVersionMissing', message: `Add a version, for example ${repository}/${chart}:1.0.0. Pacto never follows "latest".` };
  return { src: 'own', id: chart, title: `${chart} ${chartVersion}`, says: `the Helm chart ${chart}, version ${chartVersion}, from ${repository}`, tag: 'your chart', start: { wrap: { kind: 'helm', chart, chartVersion, repository } }, params: [] };
}
// A release that runs and no read lists as an offering: Pacto wraps it as it runs, today's values the defaults.
export const cfRunPick = (r: Release): CfPick => ({ src: 'run', id: r.name, title: r.name, says: `${r.name}, adopted as it runs today`, tag: `${r.cluster} / ${r.ns}`, start: { wrap: { kind: r.kind, name: r.name, namespace: r.ns } }, params: [] });
// The units that run and nobody declared: the groups of the inferred services, one per group. Found in your clusters lists
// a plain Helm release or a labelled group of objects that serves (no GitOps object declares it, and it runs more than a
// batch job); Not listed? offers every group, a lone workload as its own objects.
// ponytail: one page of 500 inferred services; page through them when a cluster runs more
const SERVES = ['Deployment', 'StatefulSet', 'DaemonSet'];
export function releasesOf(rows: { scope?: string; secondary?: string; label: string; group?: { rule: string; namespace?: string; name: string; key: string } }[], cluster: (key: string) => string): Release[] {
  const by = new Map<string, Release>();
  for (const e of rows) {
    const g = e.group, name = g?.name || e.label.split('/').pop() || e.label, ns = g?.namespace || e.scope || '';
    const key = g?.key || `${ns}/${name}`, found = !!g && ['helm', 'instance', 'part-of'].includes(g.rule) && SERVES.includes(e.secondary ?? '');
    const r = by.get(key) ?? { cluster: cluster(key), ns, name, kind: g?.rule === 'helm' || g?.rule === 'flux-helmrelease' ? 'helm' : 'objects', found };
    r.found ||= found; by.set(key, r);
  }
  return [...by.values()];
}
// ponytail: every group is named after the hub; read the member from the group key's cluster id once members run them
// total: how many inferred services Pacto reads in all, so the picker says when it holds only the first 500
// The dashboard wraps a Helm release by its name alone (observed as it runs); a group of plain objects needs its objects as
// read, which no read here carries, so the create flow offers Helm releases only (pacto block plan --start wrap:<file>
// wraps a group of objects)
export const readReleases = (): Promise<(Release[] & { total?: number }) | null> => soft(cached('arr:releases', () => Promise.all([api.fleetEntities({ ...servicesQ('inferred'), limit: 500 }), soft(readClusters())])
  .then(([l, j]) => { const more = (l.total ?? 0) > (l.entities?.length ?? 0); return Object.assign(releasesOf((l.entities ?? []) as never, () => j?.hub?.name || 'this cluster').filter((r) => r.kind === 'helm'), { total: more ? l.total : undefined }); })));

// The mistakes a draft has, each with the step that fixes it: the same rules the kernel refuses with, so the flow says
// them before a plan does.
export type CfErr = { step: number; f: string; code: string; msg: string };
// first: the block is published for the first time, so it names its owner team (the kernel's OwnerRequired, refused here
// at the field before the plan). taken: the name is already declared; the create flow never publishes a new version of
// it (#600 M15l D2): Edit on its page is the one way to change a block, so the flow refuses the name (NameTaken)
export function cfErrs(d: CfDraft, first = false, taken = false): CfErr[] {
  const out: CfErr[] = [];
  if (!d.pick) out.push({ step: 1, f: 'pick', code: 'ArgumentInvalid', msg: d.goal === 'offer' ? 'Pick what to offer.' : 'Pick a template.' });
  // the name follows the pick: nothing picked is the one thing to do
  if (d.pick && !/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(d.name)) out.push({ step: 1, f: 'name', code: 'NameInvalid', msg: 'A name is lower-case letters, digits and dashes, at most 63 characters.' });
  if (d.pick && taken) out.push({ step: 1, f: 'name', code: 'NameTaken', msg: `${d.name} is already in the catalog: change it with Edit on its page, or pick another name.` });
  if (!/^\d+\.\d+\.\d+$/.test(d.version)) out.push({ step: 2, f: 'version', code: 'VersionRequired', msg: 'A version is MAJOR.MINOR.PATCH, such as 0.1.0.' });
  // R10-06 (RC64): an offering built from an interface implements it by its pinned reference: with none read, the change
  // would implement nothing, so the refusal links to the pick (never 'Interface: postgresql 1.1.0' beside it); '' is a
  // read that found none, undefined a read still on its way
  if (d.pick?.src === 'iface' && d.ifaceRef === '') out.push({ step: 1, f: 'pick', code: 'OfferingRefNotPinned', msg: `Pacto reads no published version of ${d.pick.id} to implement: import it from a reference at Build > The catalog, or pick another interface.` });
  if (d.pick?.src === 'iface' && !d.adapters?.['']) out.push({ step: 3, f: 'adapter', code: 'SlotRequired', msg: `Pick the adapter that builds ${d.pick.id} in every environment.` });
  if (first && !d.owner.trim()) out.push({ step: 3, f: 'owner', code: 'OwnerRequired', msg: `${d.name || 'It'} is published for the first time: name the team that owns it.` });
  return out;
}

// cfStepOf: the step and the field a plan refusal's path names, so the review links the refusal to the control that
// fixes it by reference, never by its words (round 9 B4: "pick one under Found in your catalog" named a tab that does not
// exist). A path no step sets stays on the review, with no link.
export function cfStepOf(path = ''): { step: number; f: string } {
  if (!path || /^(start|template|inferred|wrap|catalog)\b/.test(path)) return { step: 1, f: 'pick' };
  if (path === 'name') return { step: 1, f: 'name' };
  if (path === 'version') return { step: 2, f: 'version' };
  if (/^owner\b/.test(path)) return { step: 3, f: 'owner' };
  if (/^(implements|adapter|adapters)\b/.test(path)) return { step: 3, f: 'adapter' };
  return { step: 4, f: '' };
}

// The change POST /api/block/plan and /api/block/publish take for the draft.
export function cfChange(d: CfDraft) {
  const base = { kind: cfKind(d.goal), name: d.name, version: d.version, ...(d.owner ? { owner: d.owner } : {}) };
  // From an interface: the offering's binding, the same edit paths pacto block plan --implements --set takes
  // R6-14 (RC67): the adapter's platform-owned values the wizard asked for, each at adapterValues.<field>, kept as JSON
  // typed by the adapter's schema (a list an array, a number a number), so the plan reads them as the adapter declares
  const av = Object.fromEntries(Object.entries(d.adapterValues ?? {}).map(([f, v]) => { try { return [`adapterValues.${f}`, JSON.parse(v) as unknown]; } catch { return [`adapterValues.${f}`, v]; } }));
  if (d.pick?.src === 'iface') return { ...base, edit: { implements: d.ifaceRef ?? '', ...Object.fromEntries(Object.entries(d.adapters ?? {}).filter(([, r]) => r).map(([e, r]) => (e ? [`adapters.${e}.ref`, r] : ['adapter', r]))), ...av } };
  return { ...base, start: d.pick?.start ?? {} };
}
// The draft as declarations for the Code view: the plan's own once Pacto planned it, the change it sends until then.
export function cfYaml(d: CfDraft, planned?: string): string {
  if (planned) return planned;
  const c = cfChange(d);
  const q = (v: unknown) => JSON.stringify(v);
  const [key, m] = 'edit' in c ? ['edit', c.edit] : ['start', c.start];
  const lines = Object.entries(m).map(([k, v]) => `  ${k}: ${q(v)}`);
  return [`# the change pacto block plan ${c.kind} sends; the declarations come from the plan`, `kind: ${c.kind}`, `name: ${q(c.name || '<name>')}`, `version: ${q(c.version)}`,
    ...(d.owner ? [`owner: ${q(d.owner)}`] : []), lines.length ? `${key}:` : `${key}: {}`, ...lines].join('\n') + '\n';
}

type Installation = components['schemas']['Fleet.Installation'];
type Registry = components['schemas']['Auditlog.RegistryState'];
type Count = components['schemas']['Auditlog.Count'];

export type RegistryData = { registries: Registry[]; kinds: Count[]; total: number; hidden: number; asOf: string; completeness: string } | null;

// A read that fails is unknown: the page says so instead of failing whole.

export const readRegistry = (): Promise<RegistryData> => soft(cached('arr:registry', () => api.audit({ limit: 1 }).then((a) => ({
  registries: a.registries ?? [], kinds: a.facets?.kinds ?? [], total: a.total, hidden: a.hidden, asOf: a.asOf ?? '', completeness: a.completeness,
}))));
// What the registry holds, regRepos(): one repository per kind of artifact the Audit log read, and the
// records and evidence that attach to them as referrers in one more. A kind is a referrer when it records something
// about an artifact (a signature, a decision, evidence) rather than being one.
export const REFERRER_KINDS = new Set(['signature', 'decision', 'evidence', 'attestation', 'sbom', 'vex', 'record']);
// obj: the one object a repository holds (an offering's own repository, oci://<registry>/platform/offerings/<name>);
// rest: the objects split out of it into their own
export type Repo = { k: string; t: string; kinds: string[]; count: number; q: string; obj?: string; rest?: string[] };
// what a repository holds, in its words (regRepos' q)
const REPO_Q: Record<string, string> = { contract: 'one repository per service', offering: 'closed parameters, fixed or tunable', 'golden-path': 'the template teams start from',
  ladder: 'the ladder and temporary environments', records: 'referrers attached to the artifacts above' };
// The kind an artifact type names, in its words: a Pacto bundle is a contract, a sigstore bundle a signature,
// conformance results evidence; any other type keeps its own name.
// (the repository it belongs in: data/api/audit.ts kindWord is what an event is, in words)
function repoKind(t: string): string {
  if (/sigstore/.test(t)) return 'signature';
  const m = t.match(/vnd\.pacto\.(?:block\.)?([a-z-]+)\.v\d/);
  const w = m ? m[1] : t;
  return ({ bundle: 'contract', conformance: 'evidence' } as Record<string, string>)[w] ?? w;
}
export function reposOf(kinds: Count[]): Repo[] {
  const title = (k: string) => k.charAt(0).toUpperCase() + k.slice(1).replace(/-/g, ' ') + (k.endsWith('s') ? '' : 's');
  const by = new Map<string, Repo>();
  for (const c of kinds) {
    const w = repoKind(c.value), ref = REFERRER_KINDS.has(w), k = ref ? 'records' : w;
    const r = by.get(k) ?? { k, t: ref ? 'Records and evidence' : title(w), kinds: [], count: 0, q: REPO_Q[k] ?? '' };
    r.kinds.push(c.value); r.count += c.count; by.set(k, r);
  }
  const all = [...by.values()];
  return [...all.filter((r) => r.k !== 'records'), ...all.filter((r) => r.k === 'records')];
}
export type RepoEvents = { events: components['schemas']['Auditlog.Event'][]; total: number } | null;
// ponytail: the offerings' own repository (rest) still lists the split-out offerings' events too; the Audit log reads no
// object exclusion yet
export const readRepo = (r: Repo): Promise<RepoEvents> => soft(cached(`arr:repo:${r.k}`, () => api.audit({ kind: r.kinds, ...(r.obj ? { object: [r.obj] } : {}), limit: 6 }).then((a) => ({ events: a.events ?? [], total: a.total }))));
// Each declared offering keeps its own repository: the first two the catalog
// declares that the Audit log names, each counted on its own, and the offerings' other artifacts stay together;
// unread, it stays one repository
export async function splitOfferings(repos: Repo[], declared: string[]): Promise<Repo[]> {
  const o = repos.find((r) => r.k === 'offering'); if (!o) return repos;
  const a = await soft(api.audit({ kind: o.kinds, limit: 200 }));
  const seen = new Set((a?.events ?? []).map((e) => e.object).filter((x): x is string => !!x));
  const objs = declared.filter((n) => seen.has(n)).slice(0, 2);
  if (!objs.length) return repos;
  const each = await Promise.all(objs.map(async (obj) => ({ ...o, k: 'offerings/' + obj, t: `Offering ${obj}`, obj, count: (await soft(api.audit({ kind: o.kinds, object: [obj], limit: 1 })))?.total ?? 0 })));
  // the rest is every offering's, its count the server's total for the kind (never a client subtraction of the parts)
  return repos.flatMap((r) => (r === o ? [...each, ...(seen.size > objs.length ? [{ ...o, t: `${o.t}, every one`, rest: objs }] : [])] : [r]));
}
// One version's events, the version drawer: the artifact itself and every record that refers to its digest.
export const readVersionRefs = (digest: string): Promise<RepoEvents> => soft(cached(`arr:ver:${digest}`, () => api.audit({ match: digest, limit: 50 }).then((a) => ({ events: a.events ?? [], total: a.total }))));
// Where a repository's artifacts live: the one repository its events name, or one repository per object.
export function repoPath(e: { registry: string; repository: string; object?: string; kind: string }[]): string {
  const paths = [...new Set(e.map((x) => `${x.registry}/${x.repository}`))];
  if (paths.length <= 1) return paths[0] ?? 'unknown';
  const x = e[0];
  return x.object && x.repository.endsWith(x.object) ? `${x.registry}/${x.repository.slice(0, -x.object.length)}<${repoKind(x.kind) === 'contract' ? 'service' : 'name'}>` : `several repositories: ${paths.slice(0, 2).join(', ')}${paths.length > 2 ? ', …' : ''}`;
}
// The platform map (#600, M10b): the metro builder over the environments read. Stations are environments, each
// ladder a line through them in promotion order, the gates on each step; the palette lists the gate types the ladders hold
// and the offerings and golden paths of the catalog. Where an offering is available per environment is no read yet
// (515-S13): the map never draws a guess.
export type MapGate = { type: string; label: string; steps: number; rule: string };
// What a gate holds, in plain words, from the promoter's own rule for its type: the words a
// palette tile's title and a gate's card name
export function gateWords(g: { type: string; label: string; rule: string }): string {
  switch (g.type) {
    case 'check': return 'Contracts entering the environment must pass pacto check; teams see it at pacto check and on publish, before promotion.';
    case 'impact': return /waits for a person/.test(g.rule) ? 'No breaking change for consumers; an unknown impact holds.' : 'No breaking change for declared consumers.';
    case 'readiness': { const m = g.label.match(/\d+/); return m ? `Readiness ${m[0]} or more.` : `${g.rule}.`; }
    case 'person': return 'A person approves; never the author, never the person an agent acts for; an agent may prepare, not approve.';
    case 'vuln': case 'vulnerabilities': return vulnRuleWords(g.rule) || `${g.rule}.`;
  }
  return g.rule ? `${g.rule}.` : g.label;
}
// avail: the offerings each environment offers, by environment name, as the newest published platform map (ladder
// document) lists them; an environment it does not list is absent (unknown), and no map read leaves avail unset
// rules: which services follow each ladder, by its slug, as the published map's assignments say (one rule per ladder)
// doc is the published platform map's own document (its limits, interfaces and maxLifetime stay as published unless the
// draft changes them); bvals the values of each gate block by name, the rule its Edit gate opens with
export type PlatformMap = { rungs: Rung[]; ladders: Ladder[]; gates: MapGate[]; gateHolds?: Record<string, number | 'unknown'>; asOf: string; completeness: string; avail?: Record<string, string[]>; rules?: Record<string, EdRule>; blocks?: Record<string, string>; doc?: Record<string, unknown>; bvals?: Record<string, Record<string, unknown>>; was?: NonNullable<PlatformMap> } | null;
// doc is the newest published platform map: a ladder or an environment it declares that no Stage follows yet is drawn too
// (its gates the map's, none run yet), so Path to production draws the map a person published and a publish never drops
// one; blocks types its gate blocks (gateBlocksOf).
export function mapOf(env: Parameters<typeof graphOf>[0], hub = '', doc?: Record<string, unknown>, blocks: Record<string, string> = {}): NonNullable<PlatformMap> {
  const { rungs, ladders } = graphOf(env, null, hub);
  const idOf = (n: string) => rungs.find((r) => slugName(r.name) === n)?.id;
  for (const e of (doc?.environments ?? []) as { name?: unknown }[]) if (typeof e?.name === 'string' && !idOf(e.name)) rungs.push({ id: e.name, name: e.name, source: 'declared', prov: 'declared on the platform map, no Stage yet', ups: [], envs: [], ladders: [] });
  for (const l of (doc?.ladders ?? []) as { name?: unknown; path?: unknown; gates?: Record<string, unknown> }[]) {
    if (typeof l?.name !== 'string' || !Array.isArray(l.path)) continue;
    const path = (l.path as unknown[]).map((x) => idOf(String(x)) ?? String(x));
    if (ladders.some((x) => x.path.join('>') === path.join('>'))) continue;
    const gates = Object.fromEntries(Object.entries(l.gates ?? {}).map(([k, v]) => [k.split('>').map((x) => idOf(x) ?? x).join('>'), (Array.isArray(v) ? v : []).map(String).map((b) => { const t = blocks[b] ?? b; return { type: t, label: t, state: 'clear', rule: `Set by the gate block ${b} (the platform map's; no Stage runs it yet)`, stages: 0, block: b, platform: true }; })]));
    ladders.push({ id: path.join('>'), name: l.name, colour: ladders.length % 6, path, gates, services: 0, provenance: 'declared', source: 'the platform map', gatesRead: true });
  }
  const gates = new Map<string, MapGate>();
  for (const l of ladders) for (const gs of Object.values(l.gates)) for (const g of gs) {
    const m = gates.get(g.type) ?? { type: g.type, label: g.label, steps: 0, rule: g.rule };
    m.steps++;
    gates.set(g.type, m);
  }
  return { rungs, ladders, gates: [...gates.values()], gateHolds: gateHoldsOf(env), asOf: env.asOf, completeness: env.completeness };
}
const readEnv = () => readEnvironments({});
// soft outside the cache: a read that failed is asked again next time, never remembered as unknown
export const readMap = (): Promise<PlatformMap> => soft(cached('arr:map', async () => { const [env, pm, j, pol] = await Promise.all([readEnv(), soft(Promise.resolve().then(() => api.blockList({ kind: 'ladder', pageSize: 10 }))), soft(Promise.resolve().then(() => readClusters())), soft(Promise.resolve().then(() => api.blockList({ kind: 'policy', pageSize: 200 })))]); const doc = pm?.blocks?.find((b) => b.name === 'platform-map')?.values; return { ...mapOf(env, j?.hub?.name ?? '', doc, gateBlocksOf(pol?.blocks ?? null)), avail: availOf(pm?.blocks ?? null), rules: rulesOf(pm?.blocks ?? null), blocks: gateBlocksOf(pol?.blocks ?? null), doc, bvals: Object.fromEntries((pol?.blocks ?? []).filter((b) => b.values).reverse().map((b) => [b.name, b.values!])) }; }));
// The rule each ladder of the newest published platform map is assigned by (its assignments: default, a domain, a team
// or a label), by ladder name; undefined when none was read
// The ladder a new service follows, in words, from the published platform map's assignments: the default ladder and how
// many rules assign a team, a domain or a label another one; null when no map was read (unknown, never a guess)
export function followsWords(m: PlatformMap): string | null {
  if (!m?.rules) return null;
  // plain words (cold test 2, C11): the environments the default order lists, never the order's id alone
  const rs = Object.entries(m.rules); const def = rs.find(([, r]) => r.k === 'default')?.[0]; const other = rs.length - (def ? 1 : 0);
  if (!def) return 'No order of environments is set for every new service: it follows the one its team, domain or label has, and none otherwise.';
  const l = m.ladders.find((x) => x.id === def || x.name === def);
  const envs = (l?.path ?? []).map((id) => m.rungs.find((r) => r.id === id)?.name ?? id);
  return `After you publish, its versions move through ${envs.length ? envs.join(', then ') : `the environments in the order named ${def}`}.${other ? ' A team, domain or label can have an order of its own.' : ''}`;
}
// The published gate blocks a ladder step names, by block name, as the gate type the Stages draw them as (a progressive
// block is drawn as waves, a vulnerability block as vuln, an approval as person): a step that names a block opens its gate
export function gateBlocksOf(blocks: { name: string; values?: Record<string, unknown> }[] | null): Record<string, string> {
  // the list is newest first: the newest of each name wins
  return Object.fromEntries((blocks ?? []).filter((b) => typeof b.values?.type === 'string').reverse().map((b) => [b.name, DRAWN_AS[b.values!.type as string] ?? (b.values!.type as string)]));
}
export function rulesOf(blocks: { name: string; values?: Record<string, unknown> }[] | null): Record<string, EdRule> | undefined {
  const as = blocks?.find((b) => b.name === 'platform-map')?.values?.assignments;
  if (!Array.isArray(as)) return undefined;
  const out: Record<string, EdRule> = {};
  for (const a of as as Record<string, unknown>[]) { if (typeof a?.ladder !== 'string' || out[a.ladder]) continue;
    if (a.default === true) out[a.ladder] = { k: 'default' }; else for (const k of ['domain', 'team', 'label'] as const) if (typeof a[k] === 'string') { out[a.ladder] = { k, v: a[k] as string }; break; } }
  return out;
}
// The offerings each environment offers, from the newest platform map the registry holds (the platform map named
// platform-map, newest first in the list); undefined when none was read, so every environment stays unknown
export function availOf(blocks: { name: string; values?: Record<string, unknown> }[] | null): Record<string, string[]> | undefined {
  const envs = blocks?.find((b) => b.name === 'platform-map')?.values?.environments;
  if (!Array.isArray(envs)) return undefined;
  return Object.fromEntries(envs.filter((e) => e && typeof e.name === 'string' && Array.isArray(e.offerings)).map((e) => [e.name as string, (e.offerings as unknown[]).map(String)]));
}
// Where each version runs, the "in prod, staging": the environments whose Stage runs a digest, by digest: the
// deploy artifact (EnvironmentRow.pointer) and the digest-pinned contract it names (contractRef); partial when the Stages
// read is, so a version with no environment may still run somewhere
export type Runs = { by: Record<string, string[]>; partial: boolean } | null;
export function runsOf(env: { environments?: { environment: string; pointer?: string; contractRef?: string }[] | null; completeness?: string }): NonNullable<Runs> {
  const by: Record<string, string[]> = {};
  for (const r of env.environments ?? []) for (const d of new Set([r.pointer, r.contractRef?.match(/sha256:[0-9a-f]+$/)?.[0]])) if (d && !(by[d] ??= []).includes(r.environment)) by[d].push(r.environment);
  return { by, partial: env.completeness !== 'complete' };
}
export const readRuns = (): Promise<Runs> => soft(cached('arr:runs', () => readEnv().then(runsOf)));
// the joined member clusters an environment can run on, hub first; null when Pacto could not read the joins
// the joined members a placement may name: the hub and every member a person approved, never a join request still pending
export const readClusterNames = (): Promise<string[] | null> => soft(cached('arr:clusters', () => readClusters().then((j) => (j ? [j.hub?.name, ...(j.clusters ?? []).filter(clusterJoined).map((c) => c.name)].filter((x): x is string => !!x) : null))));
// Each environment's environment offering, by environment: the target.offering of every published placement (pacto block
// list --kind placement); null when Pacto could not read the placements, so an offering is unknown, never none
export const readEnvOfferings = (): Promise<Record<string, string> | null> => soft(cached('arr:envoff', () => api.blockList({ kind: 'placement' }).then((l) => {
  const out: Record<string, string> = {};
  for (const b of l.blocks ?? []) { const v = b.values as { environment?: string; target?: { offering?: string } } | undefined; if (v?.environment && v.target?.offering) out[v.environment] = v.target.offering; }
  // ponytail: one page (the kernel's most); a second page reads unknown, page through when placements outgrow it
  return l.partial || l.nextCursor ? null : out;
})));
export const PINNED = /^[^@\s]+@sha256:[a-f0-9]{64}$/;
export const readCatalog = (): Promise<Catalog | null> => soft(catalog());

// The platform map as its document takes it (ladder.schema.json): the environments, the named ladders over them
// with the gate blocks on each step keyed <from>><to>, and one assignment per rule the draft sets; all values from the
// read. A name the read gives in a form the document refuses (a ladder read from its Stages is "test → prod") is written
// as its slug. Code mode shows it as YAML and Preview the impact plans it.
export const slugName = (v: string) => v.toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 63);
// The gate block a step names for gate x: the block the published map names (the server's read keeps its own name), the
// type's name for a gate this draft adds (the block it plans), none for a gate only the Stages set.
// ponytail: with the map's gate blocks unread the type names stand in, as before the read named them; the plan shows them
const blockOf = (l: { gatesRead?: boolean }, x: { type: string; state: string; block?: string }) => x.block ?? (x.state.startsWith('draft') || !l.gatesRead ? slugName(x.type) : '');
// The published entry of an environment in the platform map, without what the draft writes itself: its name, its
// offerings and its upstreams (the promotion order the ladders' paths give; a published list would contradict a reorder,
// LadderNotLinear)
export function docEnv(m: Pick<NonNullable<PlatformMap>, 'doc'>, name: string): Record<string, unknown> | undefined {
  const e = (m.doc?.environments as Record<string, unknown>[] | undefined)?.find((x) => x?.name === slugName(name));
  if (!e) return undefined;
  const { name: _n, offerings: _o, upstreams: _u, ...rest } = e; void _n; void _o; void _u; return Object.keys(rest).length ? rest : undefined;
}
// R8-07 (RC73): what is written is the published document with only the draft's difference on it (data/flows/mapPatch.ts),
// never the normalized model whole; m.was is the published map an edGraph drew the draft over
export function mapDoc(m: NonNullable<PlatformMap>, d?: EdDraft): Record<string, unknown> {
  const next = modelDoc(m, d);
  return m.doc ? patchDoc(m.doc, modelDoc(m.was ?? m), next) : next;
}
function modelDoc(m: NonNullable<PlatformMap>, d?: EdDraft): Record<string, unknown> {
  const env = (id: string) => slugName(m.rungs.find((r) => r.id === id)?.name ?? id);
  const rules = (d?.ladders ?? []).flatMap((l) => (l.rule ? [[m.ladders.find((x) => x.id === l.id)?.name ?? l.name, l.rule] as const] : []));
  // what the draft does not change is written as published: an environment's limits and interfaces, and maxLifetime
  const ml = d && d.maxLifetime !== undefined ? d.maxLifetime : (m.doc?.maxLifetime as string | undefined);
  const extra = (r: Rung) => { const e = d?.envs.find((x) => x.id === r.id); return e && 'doc' in e ? e.doc : docEnv(m, r.name); };
  return {
    ...(ml ? { maxLifetime: ml } : {}),
    environments: m.rungs.map((r) => { const o = d?.avail?.[r.id] ?? m.avail?.[slugName(r.name)]; return { name: slugName(r.name), ...(o?.length ? { offerings: o } : {}), ...(extra(r) ?? {}) }; }),
    ladders: m.ladders.map((l) => {
      const g = Object.entries(l.gates).map(([k, v]) => [k, [...new Set(v.map((x) => blockOf(l, x)).filter(Boolean))]] as const).filter(([, v]) => v.length);
      return { name: slugName(l.name), path: l.path.map(env), ...(g.length ? { gates: Object.fromEntries(g.map(([k, v]) => [k.split('>').map(env).join('>'), v])) } : {}) };
    }),
    ...(rules.length ? { assignments: rules.map(([n, r]) => ({ ladder: slugName(n), [r.k]: r.k === 'default' ? true : r.v ?? '' })) } : {}),
  };
}
export const mapYaml = (m: NonNullable<PlatformMap>, d?: EdDraft): string => toYaml(mapDoc(m, d)).replace(/^\n/, '') + '\n';
// The ladder change for the draft: the form's document, or the Code view's text when a person edited it.
// ponytail: an edited Code view is read as JSON (the app carries no YAML parser); one replaces it when the app needs it
export function ladderChange(m: NonNullable<PlatformMap>, d: EdDraft, src: string): { kind: 'ladder'; name: string; values: Record<string, unknown> } | { code: string; message: string } {
  let values: unknown = src === mapYaml(m, d) ? mapDoc(m, d) : null;
  // an edited Code view is read as the YAML it shows (JSON is read too); a line it cannot read is refused at that line
  if (!values) try { values = parseYaml(src); } catch (e) { return { code: 'ArgumentInvalid', message: `The edited Code view is not YAML Pacto can read, ${e instanceof Error ? e.message : String(e)}. Fix that line, or Discard the edit to plan the form.` }; }
  if (!values || typeof values !== 'object' || Array.isArray(values)) return { code: 'ArgumentInvalid', message: 'The edited Code view is not a platform map: write environments and ladders as keys, or Discard the edit to plan the form.' };
  return { kind: 'ladder', name: 'platform-map', values: values as Record<string, unknown> };
}

// The platform map draft as the block changes one Review and publish plans (MapReview and the canvas): the draft's gate
// blocks, the platform map (ladder/platform-map) and every placement its environments write. A draft that does not plan
// throws its refusal. origin: canvas on a change the canvas draws, so an environment it adds denies by default.
export function mapChanges(m: NonNullable<PlatformMap>, G: NonNullable<PlatformMap>, d: EdDraft, runsOn: (sel: string) => string[], src: string, origin = ''): Record<string, unknown>[] {
  const errs = edErrors(d, m);
  if (errs.length) throw { code: errs[0][0], message: errs[0][1] };
  const c = ladderChange(G, d, src); if ('code' in c) throw c;
  const pol = Object.entries(d.pol ?? {}).map(([name, values]) => ({ kind: 'policy', name, values }));
  return [...pol, origin ? { ...c, origin } : c, ...edPlacements(d, runsOn)];
}

// A Runs on selector as [label, value], null when it is not label=value; and the clusters whose labels match it.
export const selOf = (sel: string): [string, string] | null => { const m = sel.trim().match(/^([^=\s]+)=([^=\s]+)$/); return m ? [m[1], m[2]] : null; };
export function selMatch(sel: string, clusters: string[], labels: ClusterLabels): string[] {
  const kv = selOf(sel); return kv && labels ? clusters.filter((c) => labels.get(c)?.[kv[0]] === kv[1]) : [];
}
// the clusters' labels, by name and UID, from the candidates the hub matched (inferred); null when unread
export const readClusterLabels = (): Promise<ClusterLabels> => readClusters().then(clusterLabels, () => null);
// The ladder editor's draft (#600, M10b), edState(): the environments and ladders the read answers, edited
// here and kept for this tab until it is published or discarded. Pacto writes nothing from it: Preview the impact plans
// the draft's declarations through POST /api/block/plan and Publish sends the reviewed plan to /api/block/publish.
// rule is which services follow a ladder, written as the platform map's
// assignments. The read does not name it for a published ladder, so an unset rule keeps what is published and only a
// rule set here is written.
export type EdRule = { k: 'default' | 'domain' | 'team' | 'label'; v?: string };
// avail is an environment's whole offerings list once the draft adds one there: what the catalog
// says is available plus what was added, written as the platform map's environments[].offerings. It is only set where
// the catalog's availability for that environment is known, so the list never drops an offering Pacto could not see.
// gates are the gate types the draft puts on a ladder's step (<from>><to>), on top of the ones the read gives it
// (gateAttach: dragged from the Gates palette or picked under + Add gate), written as the ladder's gates.
// drop are the gate types the draft takes off a step the read gives them (the step card's Remove), written as the ladder
// without them.
// sel is an environment's Runs on, a cluster label selector (region=eu): the clusters whose labels match run it, each
// written as a placement. off is a new environment offering for an environment that runs on one, pinned by digest: its
// placement (named after the environment) is planned again with it.
// doc is the environment's own entry of the platform map besides its name and offerings (limits, interfaces), as published
// until the panel changes it. place are the placements the draft adds (a cluster and its namespace, named as Pacto names
// them) and unplace the published placements it removes, each planned with the ladders by the one Review and publish.
// maxLifetime is the platform map's cap on every temporary environment ('' takes it off).
// pol are the gate blocks (kind policy) the draft writes, by name: a check added on a step or edited in its panel, planned
// and published before the platform map that names them (#600 M16 phase 9).
export type EdPlace = { name: string; cluster: string; ns?: string };
export type EdDraft = { envs: { id: string; name: string; sel?: string; off?: string; doc?: Record<string, unknown>; place?: EdPlace[]; unplace?: string[] }[]; ladders: { id: string; name: string; path: string[]; rule?: EdRule; gates?: Record<string, string[]>; drop?: Record<string, string[]> }[]; avail?: Record<string, string[]>; maxLifetime?: string; pol?: Record<string, Record<string, unknown>> };
export type EdErr = [code: string, msg: string];
const ED_KEY = 'pacto-ladder-draft';
export const edFrom = (m: NonNullable<PlatformMap>): EdDraft => ({ envs: m.rungs.map((r) => { const doc = docEnv(m, r.name); return { id: r.id, name: r.name, ...(doc ? { doc } : {}) }; }), ladders: m.ladders.map((l) => { const rule = m.rules?.[slugName(l.name)]; return { id: l.id, name: l.name, path: [...l.path], ...(rule ? { rule } : {}) }; }) });
// Audit r3 W02 (RC46): the draft is stored with the published map it edits (from) and the state already asked for (asked):
// a draft over a map published again since is re-based keeping every edit (edRebase), the unsaved count is the edits not
// yet asked (edPending) while the summary diffs the whole draft against what is published (edDiff), and a publish clears
// it (edSave(null)) while an ask keeps it as the open draft the next ask adds to (edAsked).
// three keys, the draft itself kept where it always was: the draft, the map it edits and the state already asked for
type EdRec = { draft: EdDraft; from?: EdDraft; asked?: EdDraft };
let edBase: EdDraft | null = null; // the published map the page last loaded, which edSave records the draft against
// round 3 M4 (RC46): the draft lives in the one draft store (data/draftStore.ts), keyed platform-map/platform with the map it
// edits as its base and the state already asked: a publish of ladder/platform-map clears it, an ask marks it asked
const ED = ['platform-map', 'platform'] as const;
const edRead = (): EdRec | null => { const r = drafts.read<EdDraft>(...ED); return r && Array.isArray(r.value?.envs) && Array.isArray(r.value?.ladders) ? { draft: r.value, ...(r.base ? { from: r.base } : {}), ...(r.asked ? { asked: r.asked } : {}) } : null; };
// edKey (RC46): the platform map draft's stored record (object, source map, base): the one Discard removes
export const edKey = (): string => { const r = drafts.read<EdDraft>(...ED, 'map'); return r ? drafts.recId(r) : ''; };
const edWrite = (r: EdRec | null) => drafts.replace<EdDraft>(...ED, r ? { rev: r.from ? drafts.revOf(r.from) : '', value: r.draft, base: r.from ?? null, asked: r.asked ?? null, source: 'map' } : null);
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
// Every edit draft d made on base from, carried onto base to: an environment or ladder it added, changed or deleted keeps
// that edit, the rest follow to, and the overlays only an edit sets (availability, the lifetime cap, gate blocks) stay.
export function edRebase(from: EdDraft, d: EdDraft, to: EdDraft): EdDraft {
  const carry = <T extends { id: string }>(f: T[], x: T[], t: T[]): T[] => [
    ...t.filter((e) => !(f.some((o) => o.id === e.id) && !x.some((o) => o.id === e.id))).map((e) => { const was = f.find((o) => o.id === e.id), now = x.find((o) => o.id === e.id); return was && now && !same(was, now) ? now : e; }),
    ...x.filter((e) => !f.some((o) => o.id === e.id) && !t.some((o) => o.id === e.id))];
  const { envs: _e, ladders: _l, ...over } = d;
  return { ...over, envs: carry(from.envs, d.envs, to.envs), ladders: carry(from.ladders, d.ladders, to.ladders) };
}
export function edLoad(m: NonNullable<PlatformMap>): EdDraft {
  const to = edFrom(m); edBase = edFrom(m); // its own copy: the page edits what edLoad returns
  const r = edRead();
  if (!r) return to;
  if (!r.from || same(r.from, to)) return r.draft; // a draft saved before its base was recorded is taken as made on this map
  // published again since: every edit carries over; the open ask was planned on the old map, so the next ask starts it again
  const draft = edRebase(r.from, r.draft, to);
  edWrite({ draft, from: to });
  return draft;
}
// The draft's changes not yet asked for: what the unsaved bar counts, each change once (an ask already holds the rest).
export function edPending(m: NonNullable<PlatformMap>, d: EdDraft): string[] {
  const a = edRead()?.asked; if (!a) return edDiff(m, d);
  const held = new Set(edDiff(m, a));
  return edDiff(m, d).filter((t) => !held.has(t));
}
// the state of the draft an ask already holds, null when nothing was asked
export const edAskedDraft = (): EdDraft | null => edRead()?.asked ?? null;
// R10-07 (RC46): what the draft writes outside the platform map document (where an environment runs, its placements and
// the gate checks it sets), each with the object it changes, so the one review counts and says them beside docChanges
export function edExtras(m: NonNullable<PlatformMap>, d: EdDraft): { text: string; of: string }[] {
  const out: { text: string; of: string }[] = [];
  d.envs.forEach((e) => { const of = `environment:${slugName(e.name)}`; if (e.sel) out.push({ text: `${e.name} runs on ${e.sel}`, of }); if (e.off) out.push({ text: `${e.name} runs on the environment offering ${e.off}`, of });
    (e.place ?? []).forEach((p) => out.push({ text: `Place ${e.name} on cluster ${p.cluster}${p.ns ? `, namespace ${p.ns}` : ''}`, of: `placement:${p.name}` })); (e.unplace ?? []).forEach((n) => out.push({ text: `Remove placement ${n}`, of: `placement:${n}` })); });
  const added = new Set(d.ladders.flatMap((l) => Object.values(l.gates ?? {}).flat()));
  Object.entries(d.pol ?? {}).forEach(([n, v]) => { if (!added.has(n) || m.blocks?.[n]) out.push({ text: `${m.blocks?.[n] ? 'Change' : 'Set'} the ${gateName(String(v.type ?? n)).toLowerCase()} check ${n}`, of: `policy:${n}` }); });
  return out;
}
// An ask holds draft d: it stays the draft the next edit and ask build on, with nothing left unsaved.
export const edAsked = (d: EdDraft) => { const r = edRead(); edWrite({ draft: d, from: r?.from ?? edBase ?? d, asked: d }); };
// A new ladder in the draft, the + New ladder (Build map and Environments alike): ladder-<n> over the first two
// steps of the first ladder, followed by a domain rule to fill in. Returns its id.
export function edNewLadder(x: EdDraft): string {
  let n = 1; while (x.ladders.some((l) => l.id === `ladder-${n}`)) n++;
  const id = `ladder-${n}`;
  x.ladders.push({ id, name: id, path: x.ladders[0]?.path.slice(0, 2) ?? x.envs.slice(0, 2).map((e) => e.id), rule: { k: 'domain', v: '' } });
  return id;
}
// A form edit replaces a hand-edited Code view of the draft: the YAML typed in Build > Advanced
// (edCode) is the draft's own text until the next form edit, and the one Review and publish plans it.
const CODE = ['platform-map-code', 'platform'] as const;
export const edSave = (d: EdDraft | null) => { const r = edRead(); edWrite(d ? { draft: d, from: r?.from ?? edBase ?? d, ...(r?.asked ? { asked: r.asked } : {}) } : null); drafts.clear(...CODE); };
export const edCode = (): string | null => drafts.read<string>(...CODE)?.value ?? null;
export const edSaveCode = (v: string | null) => { if (v == null) drafts.clear(...CODE); else drafts.save(...CODE, v, { base: { rev: '' }, source: 'code' }); };
// One offering's availability in one environment, in the shared platform map draft (#600 M15l D10): the Build map's
// station Add, the offering page and the create flow's step 3 all edit it through here, and the Build unsaved changes bar reviews
// and publishes it with the rest of the draft. have is what the environment offers now; null (unknown) changes nothing,
// so an offering Pacto could not see is never dropped. Returns whether the draft changed.
export function edAvail(x: EdDraft, id: string, have: string[] | null, name: string, on: boolean): boolean {
  if (!have || have.includes(name) === on) return false;
  x.avail = { ...(x.avail ?? {}), [id]: on ? [...have, name] : have.filter((o) => o !== name) };
  return true;
}
// What one environment offers (#600 M15p): the draft's list, else what the published platform map lists for it, else
// the declared offerings the catalog reports available there by its label; null when none knows (no map lists it, and
// the catalog does not hold every offering or one offering's availability is unknown), so nothing is added there without
// dropping what Pacto could not see. The Build map and the offering's availability chips read it alike.
// ponytail: matches availability's environment label to the station's id or name; an aggregate per-environment read
// when the labels and the Stage environments differ
export function availIn(d: EdDraft | null, map: PlatformMap, cat: Catalog | null, r: { id: string; name: string }): string[] | null {
  const ds = (cat?.offerings ?? []).filter((o) => o.prov === 'declared');
  const fromCat = !cat || cat.offTotal > ds.length || ds.some((o) => !o.envs || o.envsPartial) ? null : ds.filter((o) => o.envs!.includes(r.id) || o.envs!.includes(r.name)).map((o) => o.n);
  return d?.avail?.[r.id] ?? map?.avail?.[slugName(r.name)] ?? fromCat;
}
// One environment's edits in the draft (#600 M15i), the only ones the dashboard makes: the environment panel calls them
// from Build and from Delivery alike. Each answers the refusal it hits at the field, and then the draft is unchanged.
const ENV_NAME = { test: validName };
export function edRenameEnv(x: EdDraft, id: string, v: string): EdErr | null {
  v = v.trim();
  if (!ENV_NAME.test(v)) return ['NameInvalid', `${v || 'An empty name'} is no name: lowercase letters, digits and dashes, at most 63.`];
  if (x.envs.some((e) => e.id !== id && sameName(e.name, v))) return ['NameTaken', `${v} is already the name of another environment.`];
  const e = x.envs.find((y) => y.id === id); if (!e) return ['NotFound', `No environment ${id} in the draft.`];
  e.name = v; return null;
}
// Runs on takes a cluster selector (region=eu) or an environment offering by reference, pinned by digest
// (registry/path@sha256:…); was is the offering its published placement names, so writing it again changes nothing
export function edRunsOn(x: EdDraft, id: string, v: string, was?: string): EdErr | null {
  const e = x.envs.find((y) => y.id === id); if (!e) return ['NotFound', `No environment ${id} in the draft.`];
  v = v.trim();
  if (/^[a-z0-9.-]+(:\d+)?\/[^\s=]+$/i.test(v)) {
    if (!PINNED.test(v)) return ['BlockRefNotPinned', 'Name the environment offering by digest, such as registry.example.com/offerings/vcluster@sha256:…'];
    e.sel = undefined; e.off = v !== was ? v : undefined;
  } else {
    if (v && !selOf(v)) return ['ParameterOutOfRange', 'Use label=value, e.g. region=eu.'];
    e.sel = v || undefined; e.off = undefined;
  }
  return null;
}
// Retire takes the environment off every ladder: nothing new promotes into it, what runs there keeps running
export const edRetireEnv = (x: EdDraft, id: string) => x.ladders.forEach((l) => (l.path = l.path.filter((p) => p !== id)));
// Delete leaves the draft only once no ladder passes through it: retire it first
export function edDeleteEnv(x: EdDraft, id: string): EdErr | null {
  const used = x.ladders.filter((l) => l.path.includes(id)).map((l) => l.name);
  if (used.length) return ['EnvironmentInUse', `used by ${used.join(', ')}; retire it or remove it from ${used.length === 1 ? 'that ladder' : 'those ladders'} first.`];
  x.envs = x.envs.filter((e) => e.id !== id); return null;
}
export function edAddEnv(x: EdDraft): string {
  let n = 1; while (x.envs.some((e) => e.id === `new-${n}`)) n++;
  x.envs.push({ id: `new-${n}`, name: `env-${n}` }); return `new-${n}`;
}
// A placement on a joined cluster, named as Pacto names it (<environment>-<cluster>) in the namespace named after the
// environment: one the draft removed comes back, one already there is refused at the field
export const plcName = (env: string, c: string) => slugName(`${env}-${c.split('/')[0]}`);
export function edPlace(x: EdDraft, id: string, cluster: string, published: string[] = [], p?: Partial<EdPlace>): EdErr | null {
  const e = x.envs.find((y) => y.id === id); if (!e) return ['NotFound', `No environment ${id} in the draft.`];
  if (!cluster) return ['ParameterRequired', 'Pick a joined cluster.'];
  const name = p?.name ?? plcName(e.name, cluster);
  if (e.unplace?.includes(name)) { e.unplace = e.unplace.filter((u) => u !== name); return null; }
  if (exists([...published, ...(e.place ?? []).map((q) => q.name)], name)) return ['AlreadyExists', `${e.name} is already placed on ${cluster}.`];
  e.place = [...(e.place ?? []), { name, cluster, ns: p && 'ns' in p ? p.ns : slugName(e.name) }]; return null;
}
// a placement the draft added leaves the draft; a published one is planned as a delete
export function edUnplace(x: EdDraft, id: string, name: string): EdErr | null {
  const e = x.envs.find((y) => y.id === id); if (!e) return ['NotFound', `No environment ${id} in the draft.`];
  if (e.place?.some((q) => q.name === name)) { e.place = e.place.filter((q) => q.name !== name); return null; }
  e.unplace = [...new Set([...(e.unplace ?? []), name])]; return null;
}
// An environment's limits (ladder.schema.json environments[].limits), one field at a time; the fields the panel does not
// show (a node selector, namespace labels) are kept as published
export type LimKey = 'cpu' | 'mem' | 'pods' | 'defCpu' | 'deny' | 'ingress';
type Lim = { resourceQuota?: { hard?: Record<string, string> }; limitRange?: { type: string; defaultRequest?: Record<string, string> }[]; defaultDeny?: boolean; ingressClassName?: string; [k: string]: unknown };
const QUOTA: Partial<Record<LimKey, string>> = { cpu: 'requests.cpu', mem: 'requests.memory', pods: 'pods' };
export function limitOf(l: Lim | undefined, k: LimKey): string | boolean | undefined {
  if (!l) return undefined;
  if (QUOTA[k]) return l.resourceQuota?.hard?.[QUOTA[k]!];
  if (k === 'defCpu') return l.limitRange?.find((x) => x.type === 'Container')?.defaultRequest?.cpu;
  return k === 'deny' ? l.defaultDeny : l.ingressClassName;
}
export function setLimit(l: Lim, k: LimKey, v: string | boolean): Lim {
  const out: Lim = JSON.parse(JSON.stringify(l));
  if (QUOTA[k]) { const hard = { ...(out.resourceQuota?.hard ?? {}) }; if (v === '' || v == null) delete hard[QUOTA[k]!]; else hard[QUOTA[k]!] = String(v); if (Object.keys(hard).length) out.resourceQuota = { hard }; else delete out.resourceQuota; }
  else if (k === 'defCpu') { const rest = (out.limitRange ?? []).filter((x) => x.type !== 'Container'); const c = (out.limitRange ?? []).find((x) => x.type === 'Container'); const dr = { ...(c?.defaultRequest ?? {}) }; if (v === '') delete dr.cpu; else dr.cpu = String(v); out.limitRange = Object.keys(dr).length ? [...rest, { ...(c ?? { type: 'Container' }), defaultRequest: dr }] : rest; if (!out.limitRange.length) delete out.limitRange; }
  else if (k === 'deny') out.defaultDeny = !!v;
  else if (v === '') delete out.ingressClassName; else out.ingressClassName = String(v);
  return out;
}
export function edLimit(x: EdDraft, id: string, k: LimKey, v: string | boolean): EdErr | null {
  const e = x.envs.find((y) => y.id === id); if (!e) return ['NotFound', `No environment ${id} in the draft.`];
  if (QUOTA[k] || k === 'defCpu') { if (typeof v === 'string' && v.trim() && !/^[+-]?[0-9.]+([eE][+-]?[0-9]+|[a-zA-Z]{0,2})?$/.test(v.trim())) return ['ParameterOutOfRange', `${v} is no quantity: use a number with an optional unit, such as 4, 500m or 64Gi.`]; }
  const lim = setLimit((e.doc?.limits as Lim) ?? {}, k, typeof v === 'string' ? v.trim() : v);
  const doc = { ...(e.doc ?? {}) }; if (Object.keys(lim).length) doc.limits = lim; else delete doc.limits;
  e.doc = doc; return null;
}
// The platform map's cap on every temporary environment, in days ('' takes it off)
export function edMaxLifetime(x: EdDraft, v: string): EdErr | null {
  v = v.trim(); if (v && !/^[1-9][0-9]{0,3}d$/.test(v)) return ['ParameterOutOfRange', 'Days, such as 14d: at most 9999d.'];
  x.maxLifetime = v; return null;
}
// The create-an-environment form's draft as one new environment of the shared draft (#600 M15l): its name, its limits, the
// ladders it joins (after which environment in each) and where it runs (a cluster and namespace, or an environment
// offering pinned by digest). Nothing publishes here: the one Review and publish plans it with the rest of the draft.
export type EnvNew = { name: string; limits?: Record<string, unknown>; joins: Record<string, string>; cluster?: string; ns?: string; off?: string };
export function edAddEnvFrom(x: EdDraft, n: EnvNew): EdErr | null {
  const id = edAddEnv(x); const bad = edRenameEnv(x, id, n.name);
  if (bad) { x.envs = x.envs.filter((e) => e.id !== id); return bad; }
  const e = x.envs.find((y) => y.id === id)!;
  if (n.limits) e.doc = { limits: n.limits };
  if (n.off) e.off = n.off; else if (n.cluster) e.place = [{ name: slugName(n.name), cluster: n.cluster, ...(n.ns ? { ns: n.ns } : {}) }];
  for (const [lid, after] of Object.entries(n.joins)) { const l = x.ladders.find((y) => y.id === lid); if (l) l.path.splice(l.path.indexOf(after) + 1, 0, id); }
  return null;
}
// Every placement the draft plans with the ladders: the clusters an environment's Runs on selector matches, its new
// environment offering, and the placements added in its panel or by the create form
type PlcChange = { kind: 'placement'; name: string; values: { environment: string; target: Record<string, string> } };
const plcSlug = (v: string) => v.trim().toLowerCase().replace(/[^a-z0-9-]/g, '-');
export function edPlacements(d: EdDraft, runsOn: (sel: string) => string[]): PlcChange[] {
  return d.envs.flatMap((e) => { const environment = slugName(e.name); return [
    ...(e.sel ? runsOn(e.sel).map((c): PlcChange => ({ kind: 'placement', name: plcSlug(`${e.name}-${c}`), values: { environment, target: { cluster: c } } })) : []),
    ...(e.off ? [{ kind: 'placement' as const, name: slugName(e.name), values: { environment, target: { offering: e.off } } }] : []),
    ...(e.place ?? []).map((p): PlcChange => ({ kind: 'placement', name: p.name, values: { environment, target: { cluster: p.cluster, ...(p.ns ? { namespace: p.ns } : {}) } } })),
  ]; });
}
// A path that repeats an environment is refused at the field and never enters the draft. Whether the ladders together
// make a loop is the server's judgement of the planned platform map (pkg/block PlatformMap.Check, LadderCycle at the field it
// names), which the editor's plan shows: no second cycle check here.
export function edTryPath(d: EdDraft, _lid: string, path: string[]): EdErr | null {
  const nm = (id: string) => d.envs.find((e) => e.id === id)?.name ?? id;
  const dup = path.find((x, i) => path.indexOf(x) !== i);
  return dup ? ['LadderNotLinear', `${nm(dup)} is already on this ladder; a ladder is one straight path.`] : null;
}
// One ladder's edits in the draft (#600 M15i), the only ones the dashboard makes: the ladder panel calls them from Build,
// Path to production and Delivery alike. Each answers the refusal it hits at the field, and then the draft is unchanged.
export function edRenameLadder(x: EdDraft, lid: string, v: string): EdErr | null {
  v = v.trim();
  if (!ENV_NAME.test(v)) return ['NameInvalid', `${v || 'An empty name'} is no name: lowercase letters, digits and dashes, at most 63.`];
  if (x.ladders.some((l) => l.id !== lid && sameName(l.name, v))) return ['NameTaken', `${v} is already the name of another ladder.`];
  const l = x.ladders.find((y) => y.id === lid); if (!l) return ['NotFound', `No ladder ${lid} in the draft.`];
  l.name = v; return null;
}
export function edLadderPath(x: EdDraft, lid: string, path: string[]): EdErr | null {
  const l = x.ladders.find((y) => y.id === lid); if (!l) return ['NotFound', `No ladder ${lid} in the draft.`];
  const bad = edTryPath(x, lid, path); if (bad) return bad;
  if (path.length < 2) return ['ParameterOutOfRange', 'A ladder needs at least two environments.'];
  l.path = path; return null;
}
// which services follow a ladder: an unset rule keeps the published one, which the read does not name
export function edLadderRule(x: EdDraft, lid: string, k: string, v?: string): EdErr | null {
  const l = x.ladders.find((y) => y.id === lid); if (!l) return ['NotFound', `No ladder ${lid} in the draft.`];
  l.rule = k ? { k: k as EdRule['k'], v: k === 'default' ? undefined : (v ?? l.rule?.v ?? '').trim().toLowerCase() } : undefined; return null;
}
// Retire: no new service is assigned to it; promotions already on it finish
export function edRetireLadder(x: EdDraft, lid: string): EdErr | null {
  const l = x.ladders.find((y) => y.id === lid); if (!l) return ['NotFound', `No ladder ${lid} in the draft.`];
  delete l.rule; return null;
}
// Delete: refused while services follow it (services, from the read); give them another ladder first
export function edDeleteLadder(x: EdDraft, lid: string, services: number): EdErr | null {
  if (services) return ['LadderInUse', `${plural(services, 'service follows', 'services follow')} it; give them another ladder first.`];
  x.ladders = x.ladders.filter((l) => l.id !== lid); return null;
}
// the gate block a gate type is: the published block that draws as it, else the type's name
export const blockFor = (m: Pick<NonNullable<PlatformMap>, 'blocks'>, type: string) => Object.entries(m.blocks ?? {}).find(([, t]) => t === type)?.[0] ?? type;
// A gate taken off a ladder's step in the draft: one this draft put there leaves the draft, one the read gives is dropped.
export function edDropGate(d: EdDraft, lid: string, seg: string, type: string, block?: string): EdErr | null {
  const l = d.ladders.find((x) => x.id === lid); if (!l) return ['NotFound', `No ladder ${lid} in the draft.`];
  const mine = l.gates?.[seg]?.find((t) => t === type || (!!block && t === block));
  if (mine) { l.gates![seg] = l.gates![seg].filter((t) => t !== mine); return null; }
  l.drop = { ...(l.drop ?? {}), [seg]: [...new Set([...(l.drop?.[seg] ?? []), type])] };
  return null;
}
// The gate block a gate on a step is (the block the published platform map names, else the type's name, as mapDoc writes
// a new one) and the rule its edit starts from: the block's own values when Pacto read them, else the rule the step
// states. null for a gate no block sets (the contract check, a Stage's verify, soak, vulnerability gate, waves and error
// budget): the Stage that declares it owns it, and the gate panel links to it.
export type EditRule = { t: string; n?: number; who?: string; min?: number; waves?: string; wait?: string; budget?: number | null; days?: string[]; hours?: string; bundle?: string; prov?: string };
export function gateEdit(g: { type: string; rule: string; block?: string }, v?: Record<string, unknown>): { name: string; rule: EditRule } | null {
  const name = g.block || slugName(g.type), rule = g.rule;
  if (!g.block && !['impact', 'readiness', 'person'].includes(g.type)) return null;
  const t = typeof v?.type === 'string' ? v.type : g.type === 'person' ? 'approval' : g.type === 'waves' ? 'progressive' : g.type;
  switch (t) {
    case 'impact': case 'runtime': return { name, rule: { t } };
    case 'readiness': return { name, rule: { t, min: typeof v?.minScore === 'number' ? v.minScore : Number(rule.match(/\d+/)?.[0] ?? 70) } };
    case 'approval': return { name, rule: { t, n: typeof v?.count === 'number' ? v.count : 1, who: Array.isArray(v?.approvers) ? v.approvers.join(', ') : '' } };
    case 'window': return { name, rule: { t, days: Array.isArray(v?.days) ? (v.days as string[]) : [], hours: typeof v?.hours === 'string' ? v.hours : '' } };
    case 'policy': return { name, rule: { t, bundle: typeof v?.bundle === 'string' ? v.bundle : '' } };
    case 'external': return { name, rule: { t, prov: typeof v?.provider === 'string' ? v.provider : '' } };
    case 'progressive': {
      if (v && typeof v.waves === 'number') { const n = v.waves; const sizes = Array.isArray(v.sizes) ? (v.sizes as string[]).map((x) => x.replace('%', '')) : Array.from({ length: n - 1 }, (_, i) => String(Math.round(((i + 1) * 100) / n)));
        return { name, rule: { t, waves: [...sizes, '100'].join(','), wait: typeof v.wait === 'string' ? v.wait : '', budget: typeof v.budget === 'number' ? v.budget : null } }; }
      // wavesRule's words (pkg/dashboard delivery_mapgates.go): "Moves in 3 waves of 10%, 50%, 100%, waiting 10m ..., waiting while less than 20% ..."
      const n = Number(rule.match(/Moves in (\d+) waves/)?.[1] ?? 3); const of = rule.match(/waves of ([\d%, ]+)/)?.[1];
      const waves = of ? of.split(/,\s*/).map((x) => x.replace('%', '')).filter(Boolean).join(',') : Array.from({ length: n }, (_, i) => Math.round(((i + 1) * 100) / n)).join(',');
      return { name, rule: { t, waves, wait: rule.match(/waiting (\S+) between/)?.[1] ?? '', budget: rule.match(/less than (\d+)% of the error budget/) ? Number(rule.match(/less than (\d+)%/)![1]) : null } };
    }
  }
  return null;
}
// A waves or error budget gate only the Stages set (#600 M15p): the progressive gate block that sets the same rule on the
// way into to, for every Stage there, through the create-a-gate form and the shared platform map draft (one name for both:
// Progressive rollout). null for any other gate, and for one a gate block already sets (Edit gate edits that block).
export function gateLift(g: { type: string; rule: string; block?: string }, to: string): { name: string; rule: EditRule } | null {
  if (g.block || !['waves', 'budget'].includes(g.type)) return null;
  const name = slugName(`progressive-into-${to}`).slice(0, 63);
  if (g.type === 'budget') return { name, rule: { t: 'progressive', waves: '100', wait: '', budget: Number(g.rule.match(/At least (\d+)%/)?.[1] ?? 20) } };
  return { name, rule: gateEdit({ ...g, block: name })!.rule };
}
// A name the read already answers keeps its form (a Stage may name an environment cluster/namespace); a name written here
// follows the kernel's rule.
export function edErrors(d: EdDraft, m: NonNullable<PlatformMap>): EdErr[] {
  const errs: EdErr[] = []; const en = d.envs.map((e) => e.name), ln = d.ladders.map((l) => l.name);
  const known = new Set([...m.rungs.map((r) => r.name), ...m.ladders.map((l) => l.name)]);
  if ([...en, ...ln].some((n) => !known.has(n) && !/^[a-z][a-z0-9-]*$/.test(n))) errs.push(['NameInvalid', 'Names: lowercase letters, digits and dashes; start with a letter.']);
  // RC68: two names are the same only as exact identities (data/names.ts nameKey), case and spaces folded
  if (new Set(en.map(nameKey)).size !== en.length) errs.push(['NameTaken', 'Two environments share a name.']);
  if (new Set(ln.map(nameKey)).size !== ln.length) errs.push(['NameTaken', 'Two ladders share a name.']);
  if (d.ladders.some((l) => l.path.length < 2)) errs.push(['ParameterOutOfRange', 'A ladder needs at least two environments.']);
  if (d.ladders.length && d.ladders.every((l) => l.rule) && !d.ladders.some((l) => l.rule!.k === 'default')) errs.push(['ParameterRequired', 'One ladder takes "everything else".']);
  if (d.ladders.some((l) => l.rule && l.rule.k !== 'default' && !(l.rule.v ?? '').trim())) errs.push(['ParameterRequired', 'A rule needs a value.']);
  if (d.envs.some((e) => e.sel && !selOf(e.sel))) errs.push(['ParameterOutOfRange', 'Use label=value, e.g. region=eu.']);
  if (d.envs.some((e) => e.off && !PINNED.test(e.off))) errs.push(['BlockRefNotPinned', 'Name the environment offering by digest, such as registry.example.com/offerings/vcluster@sha256:…']);
  return errs;
}
// An environment's limits in words: the quota, the default request, the network policy and the ingress class
export function limitWords(l: Lim | undefined): string {
  if (!l || !Object.keys(l).length) return 'none';
  const q = l.resourceQuota?.hard ?? {}; const dc = limitOf(l, 'defCpu');
  return [q['requests.cpu'] && `${q['requests.cpu']} CPU`, q['requests.memory'] && `${q['requests.memory']} memory`, q.pods && `${q.pods} pods`, dc && `${dc} CPU per container by default`,
    l.defaultDeny != null && (l.defaultDeny ? 'traffic from other namespaces stopped' : 'traffic from other namespaces allowed'), l.ingressClassName && `ingress ${l.ingressClassName}`].filter(Boolean).join(', ') || 'set in the platform map';
}
// What the draft changes against the read, in words.
export function edDiff(m: NonNullable<PlatformMap>, d: EdDraft): string[] {
  const out: string[] = []; const nm = (id: string) => d.envs.find((e) => e.id === id)?.name ?? m.rungs.find((r) => r.id === id)?.name ?? id;
  // one edit, one sentence (audit r3 W02): a new environment put on a ladder says where, and that ladder's path change is
  // that insert alone, so it is not said again
  const isNew = (id: string) => !m.rungs.some((r) => r.id === id);
  const onlyInsert = (l: EdDraft['ladders'][number], o?: NonNullable<PlatformMap>['ladders'][number]) => !!o && l.path.some(isNew) && l.path.filter((p) => !isNew(p)).join() === o.path.join();
  d.envs.forEach((e) => { const r = m.rungs.find((x) => x.id === e.id);
    if (!r) { const at = d.ladders.filter((l) => onlyInsert(l, m.ladders.find((x) => x.id === l.id)) && l.path.includes(e.id)).map((l) => { const i = l.path.indexOf(e.id); return ` to ${l.name}${i ? ` after ${nm(l.path[i - 1])}` : ' first'}`; }); out.push(`Add environment ${e.name}${at.join(' and')}`); }
    else if (r.name !== e.name) out.push(`Rename ${r.name} → ${e.name}`); });
  m.rungs.forEach((r) => { if (!d.envs.some((e) => e.id === r.id)) out.push(`Delete environment ${r.name}`); });
  d.envs.forEach((e) => { if (e.sel) out.push(`${e.name} runs on ${e.sel}`); if (e.off) out.push(`${e.name} runs on the environment offering ${e.off}`);
    (e.place ?? []).forEach((p) => out.push(`Place ${e.name} on cluster ${p.cluster}${p.ns ? `, namespace ${p.ns}` : ''}`)); (e.unplace ?? []).forEach((n) => out.push(`Remove placement ${n}`));
    const r = m.rungs.find((x) => x.id === e.id); if ('doc' in e && JSON.stringify(e.doc?.limits ?? null) !== JSON.stringify((r ? docEnv(m, r.name) : undefined)?.limits ?? null)) out.push(`Limits of ${e.name}: ${limitWords(e.doc?.limits as Lim | undefined)}`); });
  if (d.maxLifetime !== undefined && d.maxLifetime !== ((m.doc?.maxLifetime as string | undefined) ?? '')) out.push(d.maxLifetime ? `Temporary environments run at most ${d.maxLifetime}` : 'Temporary environments run with no cap');
  d.ladders.forEach((l) => { const o = m.ladders.find((x) => x.id === l.id); const path = l.path.map(nm).join(' → ');
    if (!o) out.push(`Add ladder ${l.name}: ${path}`); else { if (o.name !== l.name) out.push(`Rename ladder ${o.name} → ${l.name}`); if (o.path.join() !== l.path.join() && !onlyInsert(l, o)) out.push(`Ladder ${l.name}: ${path}`); }
    const was = o ? m.rules?.[slugName(o.name)] : undefined;
    if (l.rule && (l.rule.k !== was?.k || (l.rule.v ?? '') !== (was?.v ?? ''))) out.push(`${l.name} takes ${l.rule.k === 'default' ? 'everything else' : `${l.rule.k} = ${l.rule.v ?? ''}`}`);
    Object.entries(l.gates ?? {}).forEach(([sg, ts]) => { const [a, b] = sg.split('>'); ts.forEach((t) => out.push(`Gate ${t} on ${l.name}: ${nm(a)} → ${nm(b)}`)); });
    Object.entries(l.drop ?? {}).forEach(([sg, ts]) => { const [a, b] = sg.split('>'); ts.forEach((t) => out.push(`Remove gate ${t} from ${l.name}: ${nm(a)} → ${nm(b)}`)); }); });
  m.ladders.forEach((o) => { if (!d.ladders.some((l) => l.id === o.id)) out.push(`Delete ladder ${o.name}`); });
  Object.entries(d.avail ?? {}).forEach(([id, ns]) => { if (d.envs.some((e) => e.id === id)) out.push(`Offerings in ${nm(id)}: ${ns.join(', ')}`); });
  // R4-03 (RC46): one edit, one change: the check a gate added in this draft carries is part of that gate's sentence, never
  // a second change of its own
  const added = new Set(d.ladders.flatMap((l) => Object.values(l.gates ?? {}).flat()));
  Object.entries(d.pol ?? {}).forEach(([n, v]) => { if (!added.has(n) || m.blocks?.[n]) out.push(`${m.blocks?.[n] ? 'Change' : 'Set'} the ${gateName(String(v.type ?? n)).toLowerCase()} check ${n}`); });
  return out;
}
// The draft as an environment graph, the same shape Delivery draws: a new environment has no target until it is placed,
// a step keeps the gates the read gives it.
// A ladder's gates on the steps its path takes: a gate guards the way into its environment, so a step whose start left the
// path moves onto the step into the same environment now, and one into an environment that left the path goes with it
// (the platform map refuses a gate on a step the ladder does not take, LadderNotLinear)
export function onSteps<G>(gates: Record<string, G[]>, path: string[], key: (g: G) => unknown = (g) => (g as { type?: unknown }).type ?? g): Record<string, G[]> {
  const out: Record<string, G[]> = {};
  for (const [sg, gs] of Object.entries(gates)) {
    const i = path.indexOf(sg.split('>')[1]); if (i < 1) continue;
    const k = `${path[i - 1]}>${path[i]}`; out[k] = [...(out[k] ?? []), ...gs.filter((g) => !out[k]?.some((x) => key(x) === key(g)))];
  }
  return out;
}
export function edGraph(m: NonNullable<PlatformMap>, d: EdDraft): NonNullable<PlatformMap> {
  const by = new Map(m.rungs.map((r) => [r.id, r])); const ok = new Set(d.envs.map((e) => e.id));
  const ladders = d.ladders.map((l, i) => { const o = m.ladders.find((x) => x.id === l.id); const gates = { ...(o?.gates ?? {}) };
    Object.entries(l.gates ?? {}).forEach(([sg, bs]) => { const ts = bs.map((b) => { const pt = d.pol?.[b]?.type; return [m.blocks?.[b] ?? (typeof pt === 'string' ? DRAWN_AS[pt] ?? pt : b), b] as const; }); gates[sg] = [...(gates[sg] ?? []), ...ts.filter(([t]) => !gates[sg]?.some((g) => g.type === t)).map(([t, b]) => ({ type: t, label: t, state: 'draft, not published yet', rule: '', stages: 0, platform: true, group: 'proposed', ...(b !== t ? { block: b } : {}) }))]; });
    Object.entries(l.drop ?? {}).forEach(([sg, ts]) => { if (gates[sg]) gates[sg] = gates[sg].filter((g) => !ts.includes(g.type)); });
    const path = l.path.filter((x) => ok.has(x));
    return { ...(o ?? { colour: i, services: 0, provenance: 'new, not published yet', source: 'this draft' }), gates: onSteps(gates, path), id: l.id, name: l.name, path }; });
  const rungs = d.envs.map((e) => { const b = by.get(e.id); return { ...(b ?? { source: 'declared', prov: 'new, not published yet', envs: [] }), id: e.id, name: e.name, ladders: ladders.filter((l) => l.path.includes(e.id)).map((l) => l.id),
    ups: [...new Set(ladders.flatMap((l) => { const i = l.path.indexOf(e.id); return i > 0 ? [l.path[i - 1]] : []; }))] }; });
  return { ...m, rungs, ladders, was: m.was ?? m };
}
// The installation as the host reads it (capabilities), and the Audit log about the settings declaration: the
// Settings page reads its values from the first; a read that fails leaves every value unknown.
export const readInstallation = (): Promise<Installation | null> => soft(cached('arr:install', () => api.capabilities().then((c) => c.installation ?? null)));
export const readSettingsAudit = () => readAuditAbout(['pacto-settings']);
// The settings kind (511-S9): its input schema, the newest signed declarations (newest first), whether this caller
// may plan and publish settings here, and the agent access documents (null when they could not be read). Not cached: a publish shows the next version on the next read.
export async function readSettingsDecl(): Promise<SetDecl> {
  const [g, l, c, a] = await Promise.all([soft(api.blockGet({ ref: 'settings', detail: 'input_schema' })), soft(api.blockList({ kind: 'settings', pageSize: 10 })), soft(api.capabilities()), soft(api.blockList({ kind: 'agent-access' }))]);
  const unread = [...(l ? [] : ['the published settings versions']), ...(c ? [] : ['whether you may change settings'])];
  return { schema: (g?.inputSchema as SetDecl['schema']) ?? null, history: l?.blocks ?? [], write: c?.settingsWrite === true, agents: a ? a.blocks ?? [] : null, ...(unread.length ? { unread } : {}) };
}

// breakGlassOff (R9-05, RC02): why Emergency access is off for everyone, read from the newest settings version ('' while it
// is on, or when no version sets it and the chart default is unknown here): the Stage's Emergency access send carries it
// as its off, so it is disabled with this reason before it is pressed, never refused after
const BG = 'delivery.breakGlass.enabled';
export const BREAK_GLASS_OFF = 'Emergency access is off in Settings: a person on team platform turns it on before anyone can ask for it.';
export const breakGlassOff = (): Promise<string> => cached('settings:breakglass', async () => {
  const l = await soft(api.blockList({ kind: 'settings', pageSize: 1 }));
  const v = l?.blocks?.[0] ? (l.blocks[0].values as Record<string, unknown> | undefined) : undefined;
  const on = BG.split('.').reduce<unknown>((at, k) => (at && typeof at === 'object' ? (at as Record<string, unknown>)[k] : undefined), v);
  return on === false ? BREAK_GLASS_OFF : '';
});
// The settings-rollback (Roll back to version N): the confirm plans that version's values as the next signed
// settings version through the kernel (a refusal shows on the confirm), and confirming publishes the plan it showed.
let setActs = false;
export function installSettingsActs() {
  if (setActs) return;
  setActs = true;
  const plan = actions.plan, confirm = actions.confirm;
  const planned = new Map<string, { values: Record<string, unknown>; intent: string; ticket?: string }>();
  const P = 'settings-rollback:';
  actions.plan = async (id) => {
    if (!id.startsWith(P)) return plan(id);
    const v = id.slice(P.length), title = `Roll back settings to version ${v}`;
    const steps = [`Publish version ${possessive(v)} values again as a new signed version`, 'The operator reconciles it; the history keeps every version'];
    const d = await readSettingsDecl();
    const h = d.history.find((x) => versionOf(x) === v);
    if (!h) return { title, owner: PLATFORM, plan: steps, impact: '', why: '', signed: false, done: title, refused: `Pacto reads no settings version ${v}: it may be outside the newest ten.` };
    const values = (h.values ?? {}) as Record<string, unknown>;
    let refused: string | undefined;
    try {
      const p = await api.blockPlan({ kind: 'settings', values });
      planned.set(id, { values, intent: p.intentDigest ?? '', ticket: p.signTicket });
      if (p.refusals?.length) refused = p.refusals.map(refusalLine).join(' ');
    } catch (e) { refused = refusalLine(refusalOf(e)); }
    // the settings are the platform's (the server's owner of every block kind but a service): the confirm asks it
    return { title, owner: PLATFORM, plan: steps, impact: 'Settings return to what they were in that version; a sensitive setting waits for a second person.', why: d.write ? 'You may change the settings of this installation.' : 'Pacto plans it; publishing needs the settings write permission.', signed: true, done: `Rolled back settings to version ${v}`, refused };
  };
  actions.confirm = async (id) => {
    if (!id.startsWith(P)) return confirm(id);
    const x = planned.get(id);
    if (!x?.intent) throw new Error('Pacto has no plan of this version to publish');
    // every publish asks for a fresh sign-in first (data/freshSignIn.ts)
    const m = await import('../freshSignIn.ts');
    const r = await m.publishSigned([{ intentDigest: x.intent, signTicket: x.ticket }], () => send('blockPublish', { kind: 'settings', values: x.values, intentDigest: x.intent }));
    if (!r) return { said: m.NOT_SIGNED };
    window.dispatchEvent(new Event('pacto:refresh'));
    return { receipt: r.draft ? `Requested: waits for a second person · ${r.ref}` : publishedSaid(r.ref) };
  };
}

// A repository's words (508-S9): what calls Pacto in its CI and its last plan in the D9 words; unknown is never checked.
const CALLER: Record<string, string> = { old: 'CI on an old version (pacto-actions)', workflow: 'CI from its own workflow', none: 'No CI run' };
export const callerWord = (c?: string) => CALLER[c ?? ''] ?? 'CI unknown';
const PLAN: Record<string, string> = { clear: 'checked', blocked: 'blocked', unverified: 'unverified', none: 'no CI run' };
export const planWord = (s?: string) => PLAN[s ?? ''] ?? 'unknown';
export const CALLER_NEXT = 'Move to trianalab/pacto@v5';
type RepoDetail = RepositoryEntityDetail['repository'];
// R9-31 (RC40): the run strip's caption, from the marks it draws (the newest 60, oldest first): how many of each word, so a
// row of bare marks always reads (6 runs, oldest to newest: 5 checked, 1 blocked)
export // the strip's runs in words, oldest to newest: each result it holds, named, never counted (convergence round 2)
function runStripSaid(rows: readonly Pick<RepoRow, 'word'>[], max = 60): string {
  const drawn = rows.slice(0, max);
  return drawn.length ? `runs, oldest to newest, left to right: ${[...new Set(drawn.map((r) => r.word))].join(', ')}` : '';
}
export type RepoRow = { kind: string; svc: string; rev: string; href: string; tone: string; word: string; outcome: string; url?: string; at?: string };
// The Publish and CI runs list: each CI run its run records name (opening the service's runs in Metrics) and each version
// published from the repository (opening the revision), newest first.
export function repoRows(r: RepoDetail): RepoRow[] {
  const runs = (r.runs ?? []).map((x): RepoRow => ({ kind: x.kind ?? 'run', svc: x.service ?? '', rev: x.ref ?? '', href: x.service ? `#/metrics/runs?svc=${encodeURIComponent(x.service)}` : '#/metrics/runs',
    tone: toneOf('ciPlan.state', x.state), word: planWord(x.state), outcome: x.joinedBy === 'service' ? "placed by its service's repository" : '', url: x.runUrl, at: x.at }));
  const pubs = (r.publishes ?? []).map((p): RepoRow => ({ kind: 'published', svc: p.service, rev: p.version ?? p.revision.label, href: p.version ? `#/services/${encodeURIComponent(p.service)}/v/${encodeURIComponent(p.version)}` : `#/services/${encodeURIComponent(p.service)}`,
    tone: sigOf(p.signature)[0], word: sigOf(p.signature)[1], outcome: p.ref ?? '', at: p.at }));
  return [...runs, ...pubs].sort((a, b) => (b.at ?? '').localeCompare(a.at ?? ''));
}
// The README Markdown of one service's plan badge, served by this dashboard at /badge/<service>/ci-plan.svg and linked to
// the repository page. Its alt text is the "Pacto plan", naming the service only when the repository publishes
// several (one: the repository's plan is its service's).
export const badgeLine = (base: string, svc: string, repo: string, one = false) => `[![Pacto plan${one ? '' : ` for ${svc.replace(/([[\]\\])/g, '\\$1')}`}](${base}badge/${encodeURIComponent(svc)}/ci-plan.svg)](${base}#/repositories/${repo})`;

// One repository's answer (508-S9): its detail by the key the address writes out, or null when Pacto knows no repository
// by that name. A read that fails is the page's error.
export async function readRepository(path: string): Promise<RepositoryEntityDetail | null> {
  const r = await resolve('repository', path);
  const key = r && 'key' in r ? r.key : null;
  const d = key ? await detail('repository', key) : null;
  return d?.entity.kind === 'repository' ? (d as RepositoryEntityDetail) : null;
}

// Each page's read (the area's pages in views/arrives/index.ts): Build and its pages, Create, the registry,
// Welcome, Settings, an advisory and a repository.
export async function readBuildPage() {
  const [map, cat, prov, caps] = await Promise.all([readMap(), soft(catalogWithFacts()), soft(Promise.resolve().then(() => api.fleetProviders())), soft(Promise.resolve().then(() => api.capabilities()))]);
  // nothing read at all (the engine or the server did not answer): the page says why with its Try again, never a blank map
  if (!map && !cat) await readEnv();
  // the integrations the list names: the products Pacto builds on that it detected answering (Flux applies, Crossplane
  // renders, Backstage and Grafana are linked); Argo CD is a source Pacto reads, listed under Data sources
  // ponytail: a fixed family of product names; read a kind field once the providers API marks integrations
  // the portal every entity page links to is one too, as configured
  const portal = caps?.portal?.name ? [{ name: caps.portal.name, usedFor: ['catalog links from every entity page'] }] : [];
  // a traces source answering is Grafana, as Data sources names that kind (its Connect form's type is grafana)
  const obs = (prov?.meta.sources ?? []).some((x) => x.kind === 'traces' && sourceAvailable(x)) ? [{ name: 'Grafana', usedFor: ['observed calls between services'] }] : [];
  const ints = prov ? [...new Map([...(prov.providers ?? []).filter((x) => sourceAvailable(x) && /^(flux|crossplane|backstage|grafana)$/i.test(x.name)).map((x) => ({ name: x.name, usedFor: x.usedFor ?? [] })), ...portal, ...obs].map((x) => [x.name.toLowerCase(), x])).values()] : null;
  return { map, cat, ints };
}
export async function readCreatePage(r: Route) {
  const goal = goalOf(r.query)!, base = { goal, step: stepOf(r.query), use: r.query.get('use') || '' };
  if (!CF_KINDS.includes(goal[0])) return { ...base, map: await readMap() };
  const offer = goal[0] === 'offer';
  // New offering starts from what Pacto found: it reads that, never the whole catalog
  const [cat, releases, teams, reg] = await Promise.all([offer ? foundOfferings() : readCatalog(), offer ? readReleases() : null, readTeams(), readRegistry()]);
  // Where can teams use it? edits the offering's environments on the platform map draft (AvailEdit)
  const map = offer ? await readMap() : null;
  // the registry the block publishes to: the one the Audit log reads
  const registry = reg?.registries.find((x) => is('registry.state', x.state, 'read'))?.registry ?? '';
  return { ...base, cat, releases, teams, registry, map };
}
export async function readRegistryPage(r: Route) {
  const registry = await readRegistry();
  const cat = await readCatalog();
  const repos = await splitOfferings(reposOf(registry?.kinds ?? []), (cat?.offerings ?? []).filter((o) => o.prov === 'declared').map((o) => o.n));
  const cur = repos.find((x) => x.k === r.query.get('repo')) ?? repos[0];
  const ver = r.query.get('ver');
  // the imported catalogs are the catalog blocks, every one, never the ones the first page of offerings names
  const [events, refs, runs, catalogs] = await Promise.all([cur ? readRepo(cur) : null, ver ? readVersionRefs(ver) : null, readRuns(), soft(cached('arr:catalogs', async () => ((await api.blockList({ kind: 'catalog' }))?.blocks ?? []).map((x) => x.name)))]);
  return { registry, repos, cur: cur ?? null, events, ver, refs, runs, cat, catalogs: catalogs ?? [] };
}
// Settings > Safety rules lists the accepted risks: the signed, unexpired exceptions on the running revisions (fleet-overview)
export async function readSettingsPage() { const [inst, audit, clusters, gates, decl, risks] = await Promise.all([readInstallation(), readSettingsAudit(), readClusterNames(), readVGates(), readSettingsDecl(), api.fleetOverview().then((o) => o.security?.exceptions ?? [], () => null)]); return { inst, audit, clusters, gates, decl, risks }; }
// audSection of the advisory: the Audit log about the services that carry it; #/vulnerabilities alone redirects
export async function readVulnPage(r: Route) {
  const id = r.seg[1] ?? '';
  if (!id) return { id, adv: null, gates: null };
  const [adv, gates] = await Promise.all([readAffected(id), readVGates()]);
  const aud = await audAbout([...new Set((adv?.items ?? []).filter((it) => vexOf(it).found).map((it) => it.service))], id);
  return { id, adv, gates, aud };
}
export async function readRepoPage(r: Route) { const path = r.seg.slice(1).join('/'); return { path, repo: await readRepository(path) }; }
