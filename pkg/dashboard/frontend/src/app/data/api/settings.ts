// The settings (SETG, setRow, setCode, setHist; #600, build-07) on the settings kind (511-S9): Pacto's chart
// values in the groups, each row a key of the chart's values.schema.json (GET /api/block/get?ref=settings
// &detail=input_schema), its value from the newest signed settings declaration (GET /api/block/list?kind=settings).
// Every other chart key sits under "Every chart value". Before any declaration is published a value the host reads
// (capabilities) is shown with its provenance and every other one is unknown, never the chart default.
import type { components } from '../../../lib/generated/schema';
import { matchesAll } from '../../kit/match.ts';
import { SETTINGS_TAB_NAMES } from '../../kit/vocab.ts';
import { fieldsOf, show, type Field, type Group, type Schema, type Values } from '../../../lib/settings.ts';

type Installation = components['schemas']['Fleet.Installation'];
export type BlockView = components['schemas']['BlockView'];
export type SetItem = { key: string; label: string; help: string; options?: string[]; labels?: Record<string, string>; unit?: string; secret?: boolean; unset?: string; dur?: boolean };
// home (W5 P2, #706 D13): the one place a group's keys are edited: Settings keeps the installation's own facts, and a
// platform object's switches sit with it on Build > The platform (settings.homes.test.ts holds every key to one home)
export type SetHome = 'settings' | 'platform/sources' | 'platform/agents' | 'platform/safety';
export type SetGroup = { k: string; t: string; q: string; home: SetHome; own?: { text: string; href: string; link: string }; items: SetItem[] };
export type SetValue = { v: unknown; tip: string; src: string };
// unread (R14-13, RC60): the reads that failed, in words, so a failed read reads as a failure (Try again), never as
// "not published yet" or "View only"
export type SetDecl = { schema: Schema | null; history: BlockView[]; write: boolean; agents: BlockView[] | null; unread?: string[] };

// The groups over the chart's own keys. A setting whose key the chart does not carry (vulnerability
// thresholds, registry retention, request limits, log level) has no row: it arrives with the chart key that holds it.
export const SETG: SetGroup[] = [
  { k: 'profile', home: 'settings', t: 'Pacto mode', q: 'How much Pacto does', items: [
    { key: 'profile', label: 'Pacto mode', help: 'observe reads and checks; govern also gates promotions and checks conformance, and you apply the snippets it writes; platform also applies: Pacto serves offerings and golden paths and installs producers.', options: ['observe', 'govern', 'platform'] },
    { key: 'scope', label: 'Scope', help: 'Whole cluster reads every namespace; One namespace runs with no cluster-wide permissions (what used to be hardened).', labels: { cluster: 'Whole cluster', namespace: 'One namespace' } }] },
  { k: 'oci', home: 'settings', t: SETTINGS_TAB_NAMES.registry, q: 'Where state lives and how it is signed', items: [
    { key: 'registry', label: 'Registry', help: 'Every contract, record, block and this settings declaration is an OCI artifact here.' },
    { key: 'delivery.recorder.signing.keyless.enabled', label: 'Keyless signing', help: 'Sign records with the signer\'s OIDC identity instead of a stored key.' },
    { key: 'declare.trustedRoot', label: 'Trusted root', help: 'Which certificate authority and transparency log verify signatures.' }] },
  { k: 'identity', home: 'settings', t: 'Identity and trust', q: 'Who signs in and who may approve', items: [
    { key: 'dashboard.auth.oidc.issuerURL', label: 'OIDC issuer', help: 'People and agents sign in through this issuer.' },
    { key: 'declare.defaultApprovers.bootstrap', label: 'Default approvers', help: 'Who approves when a service names no owner team yet.' }] },
  { k: 'delivery', home: 'settings', t: 'Delivery', q: 'How changes reach production', own: { text: 'Environments, ladders and the gates on them (an impact gate or a readiness minimum before production) belong to the platform map, not to settings.', href: '#/build/path', link: 'Edit them in Build › Path to production' }, items: [
    { key: 'delivery.enabled', label: 'Delivery', help: 'Pacto promotes verified changes through the Stages you declare.' },
    { key: 'delivery.environments.enabled', label: 'Environments', help: 'Pacto reconciles the environments and ladders the platform map declares.' }] },
  { k: 'security', home: 'platform/safety', t: 'Security', q: 'What admission refuses and where the vulnerability gates sit', own: { text: 'Each Stage turns on its own vulnerability check in its gates and may only tighten the threshold and scan age set here.', href: '#/delivery', link: 'The gates on the Delivery map' }, items: [
    { key: 'vulnerabilities.severityThreshold', label: 'Vulnerability threshold', help: 'The lowest severity that refuses a promote on every Stage with a vulnerability check.' },
    { key: 'vulnerabilities.scanMaxAge', label: 'Oldest scan', help: 'How old a scan may be before the check waits for a person.', unset: 'not set: 7 days applies', dur: true },
    { key: 'delivery.admissionPolicies.enabled', label: 'Admission policies', help: 'The cluster refuses a workload change that skips its Stage.' },
    { key: 'delivery.admissionPolicies.allowUnguarded', label: 'Allow unguarded workloads', help: 'A workload no Stage guards is admitted; off refuses it.' }] },
  // the emergency-access switch is installation-wide: it stays in Settings (D13); each grant is asked for on a Stage
  { k: 'emergency', home: 'settings', t: 'Emergency access', q: 'Whether a Stage may hand over a role for a time', items: [
    { key: 'delivery.breakGlass.enabled', label: 'Emergency access', help: 'Makes emergency access available on a Stage (More > Emergency access). It grants nothing by itself: each grant is requested, approved by a person, time-boxed and recorded.' },
    { key: 'delivery.breakGlass.windowMinutes', label: 'Emergency access window', help: 'How long one emergency access grant lasts.', unit: 'min' }] },
  { k: 'agents', home: 'platform/agents', t: 'Agents and MCP', q: 'What agents may do', own: { text: 'What each agent may do is its agent access: the identities, tools and namespaces in one document per agent, listed above.', href: '', link: '' }, items: [
    { key: 'dashboard.mcp.enabled', label: 'MCP server', help: 'The dashboard serves MCP at /mcp with the same sign-in.' },
    { key: 'delivery.identities.agentGroups', label: 'Agent groups', help: 'The groups whose members Pacto treats as agents: they write drafts and a person signs.' }] },
  // Connecting a system (its endpoint and its credentials) is a data source; these switches only turn Pacto's own reads on
  { k: 'integrations', home: 'platform/sources', t: 'What Pacto reads', q: 'The systems Pacto builds on', own: { text: 'These switches turn Pacto\'s reads on; each system\'s endpoint and credentials are its data source above.', href: '', link: '' }, items: [
    { key: 'delivery.argocd.enabled', label: 'Argo CD', help: 'Read Applications; Stage placements can render as Applications. auto turns it on when Argo CD is installed.' },
    { key: 'delivery.flux.enabled', label: 'Flux', help: 'Read HelmReleases and Kustomizations; a Stage can drive one. auto turns it on when Flux is installed.' },
    { key: 'crossplane.offerings.enabled', label: 'Crossplane', help: 'Offerings render as claims; XRDs are found at install.' },
    { key: 'controller.cloudInventory', label: 'Cloud inventory', help: 'Read managed services from this cloud. Off: managed resources show Unknown.' }] },
  { k: 'owners', home: 'settings', t: 'Owner policy and badges', q: 'Ownership rules and what badges show', items: [
    { key: 'delivery.identities.requireOwnerTeam', label: 'Every service names an owner team', help: 'A promotion of a service with no owner team is refused.' },
    { key: 'dashboard.badges', label: 'Public badges', help: 'The owners and services whose repositories may show a status badge without sign-in, such as service:payments or team:payments.' }] },
  { k: 'advanced', home: 'settings', t: 'Runtime', q: 'Replicas, leader election and metrics', items: [
    { key: 'replicaCount', label: 'Operator replicas', help: 'One leads; the others wait.' },
    { key: 'leaderElection.enabled', label: 'Leader election', help: 'Needed when more than one operator replica runs.' },
    { key: 'metrics.enabled', label: 'Metrics', help: 'The operator serves Prometheus metrics.' }] },
];
export const SETI = SETG.flatMap((g) => g.items);
// homeOfKey: the address a settings key is edited at (its group's home); Find a setting and the palette land there
export const SET_HOME_HREF: Record<SetHome, string> = { settings: '#/settings', 'platform/sources': '#/build/path/sources', 'platform/agents': '#/build/path/agents', 'platform/safety': '#/build/path/safety' };
export const groupOfKey = (key: string) => SETG.find((g) => g.items.some((it) => it.key === key));
// SET_TAB: the Settings tab each group of home Settings sits on (People, Registry and signing, Emergency access, Chart values)
export const SET_TAB: Record<string, keyof typeof SETTINGS_TAB_NAMES> = { identity: 'people', owners: 'people', oci: 'registry', emergency: 'emergency', profile: 'chart', delivery: 'chart', advanced: 'chart' };
// a key no group holds is one of Every chart value, on Chart values
export const homeOfKey = (key: string): string => { const g = groupOfKey(key); return !g ? '#/settings/chart' : g.home === 'settings' ? `#/settings/${SET_TAB[g.k]}` : SET_HOME_HREF[g.home]; };
// setWords: everything a setting answers to (U16): its label, its key in words (breakGlass reads break glass) and its
// help; setMatch is the one matcher the settings search and the palette read
const keyWords = (k: string) => k.replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/[._-]+/g, ' ').toLowerCase();
export const setWords = (it: Pick<SetItem, 'label' | 'key' | 'help'>) => `${it.label} ${it.key} ${keyWords(it.key)} ${it.help}`;
// R4-21 (RC15): the palette's own rule (kit/match.ts), so 'break-glass' finds Emergency access here as it does there
export const setMatch = (it: Pick<SetItem, 'label' | 'key' | 'help'>, q: string) => !q.trim() || matchesAll(setWords(it), q);
const CURATED = new Set(SETI.map((it) => it.key));

// The schema's fields by key, and the chart keys no group above holds, in the schema's own groups.
export const fieldMap = (schema: Schema | null): Map<string, Field> => new Map((schema ? fieldsOf(schema) : []).flatMap((g) => g.fields).map((f) => [f.key, f]));
export const restOf = (schema: Schema | null): Group[] => (schema ? fieldsOf(schema) : []).map((g) => ({ ...g, fields: g.fields.filter((f) => !CURATED.has(f.key)) })).filter((g) => g.fields.length);

// The version a settings declaration's reference names (pacto-settings:settings-3@sha256:… is 3).
export const versionOf = (b: BlockView | undefined): string => (b ? /settings-(\d+)/.exec(b.ref)?.[1] ?? b.ref.split('@')[0].split(':').at(-1) ?? '' : '');
export const getPath = (doc: Values | undefined, key: string): unknown => key.split('.').reduce<unknown>((at, k) => (at && typeof at === 'object' ? (at as Values)[k] : undefined), doc);

// The keys two declarations set differently, as [key, was, now], for the History fold.
export function diffOf(was: Values | undefined, now: Values | undefined): [string, unknown, unknown][] {
  const leaves = (o: unknown, p: string, out: Record<string, unknown>) => {
    if (o && typeof o === 'object' && !Array.isArray(o)) { for (const [k, v] of Object.entries(o)) leaves(v, p ? `${p}.${k}` : k, out); } else if (p) out[p] = o;
    return out;
  };
  const a = leaves(was, '', {}), b = leaves(now, '', {});
  return [...new Set([...Object.keys(a), ...Object.keys(b)])].sort().filter((k) => JSON.stringify(a[k]) !== JSON.stringify(b[k])).map((k) => [k, a[k], b[k]]);
}

type Fact = { provenance: string; source: string; completeness: string };
const read = (v: unknown, f: Fact): SetValue => ({ v, src: f.provenance, tip: `${f.provenance}, from ${f.source || 'an unnamed source'}; ${f.completeness}` });
// The values the host reads, by chart key, for an installation with no settings declaration yet. A key the host does
// not read has no entry here: it is unknown.
export function setValuesOf(i: Installation | null | undefined): Record<string, SetValue> {
  if (!i) return {};
  const out: Record<string, SetValue> = {};
  if (i.profile.value?.length) out.profile = read(i.profile.value.join(','), i.profile);
  if (i.registry.value) out.registry = read(i.registry.value, i.registry);
  if (i.mcp.served != null) out['dashboard.mcp.enabled'] = read(i.mcp.served, i.mcp);
  // the provisioning engine names Crossplane or another engine; unknown says nothing about Crossplane
  if (i.provisioning.engine !== 'unknown') out['crossplane.offerings.enabled'] = read(i.provisioning.engine === 'crossplane', i.provisioning);
  // an applier names the GitOps tool delivery drives; no applier read says nothing about either tool
  for (const [k, re] of [['delivery.flux.enabled', /flux/i], ['delivery.argocd.enabled', /argo/i]] as const)
    if ((i.delivery.appliers ?? []).some((a) => re.test(`${a.manager} ${a.mode}`))) out[k] = read(true, i.delivery);
  return out;
}

// A row's value: declared in the newest declaration; else the chart default the declaration leaves in place; with no
// declaration, what the host reads; else unknown (v undefined).
export function valueAt(key: string, f: Field | undefined, decl: BlockView | undefined, host: Record<string, SetValue>): SetValue | null {
  if (decl) {
    const v = getPath(decl.values, key);
    const at = `settings version ${versionOf(decl)}${decl.signer ? `, signed by ${decl.signer}` : ''}`;
    if (v !== undefined) return { v, src: 'declared', tip: `declared in ${at}` };
    return { v: f?.def, src: 'chart default', tip: `${at} does not set it, so the chart's default applies` };
  }
  return host[key] ?? null;
}

// setShow: a row's value in words (unified audit round 1, U15, RC14): never a raw JSON blob (a rule reads as the person
// or name it matches) and never a bare "unknown" (it says why)
const ruleWord = (y: unknown): unknown => (y && typeof y === 'object' && !Array.isArray(y) ? (() => { const o = y as Record<string, unknown>; return typeof o.subject === 'string' ? o.subject.replace(/^\^|\$$/g, '').replace(/\\(.)/g, '$1') : String(o.name ?? o.id ?? Object.values(o).filter((v) => typeof v === 'string').join(' ')); })() : y);
const NOT_READ = 'not read: the installation does not report it';
export const setShow = (it: Pick<SetItem, 'labels' | 'unit'>, x: SetValue | null): string => {
  // the read that did not answer is named (not read: …), never a bare unknown
  if (!x) return NOT_READ;
  if (x.v === undefined) return x.src === 'chart default' ? 'unknown: the chart names no default for it' : NOT_READ;
  const s = show(Array.isArray(x.v) ? x.v.map((y) => it.labels?.[String(y)] ?? ruleWord(y)) : typeof x.v === 'string' ? it.labels?.[x.v] ?? x.v : x.v);
  return s + (it.unit && typeof x.v === 'number' ? ' ' + it.unit : '');
};

// setCode(): a values document as YAML; with no declaration a header says every absent key is unknown.
export function setYaml(doc: Values, ind = ''): string {
  const one = (v: unknown) => (typeof v === 'string' && (!/^[\w./@:-]+$/.test(v) || /^(true|false|null|~|\d[\d.]*)$/.test(v)) ? JSON.stringify(v) : Array.isArray(v) || (v && typeof v === 'object') ? JSON.stringify(v) : String(v));
  return Object.entries(doc).map(([k, v]) => (v && typeof v === 'object' && !Array.isArray(v) && Object.keys(v).length ? `${ind}${k}:\n${setYaml(v as Values, ind + '  ')}` : `${ind}${k}: ${one(v)}`)).join('\n');
}

// Share a catalog (round 3 W40, RC57): every catalog the installation reads, the starter catalog Pacto ships included even
// when no catalog block names it, each under the name other pages use (STARTER_LABEL for the starter one)
import { STARTER_CATALOG, STARTER_LABEL } from './arrives.ts';
export type CatalogDoc = { name: string; ref: string; identity: string; issuer: string };
export const catalogLabel = (name: string) => (name === STARTER_CATALOG ? STARTER_LABEL : name);
export function shareable(docs: CatalogDoc[], version: string): CatalogDoc[] {
  if (docs.some((d) => d.name === STARTER_CATALOG) || !version) return docs;
  return [...docs, { name: STARTER_CATALOG, ref: `ghcr.io/trianalab/pacto/${STARTER_CATALOG}:${version}`, identity: 'https://github.com/trianalab/pacto/.github/workflows/release.yml@refs/heads/main', issuer: 'https://token.actions.githubusercontent.com' }];
}
