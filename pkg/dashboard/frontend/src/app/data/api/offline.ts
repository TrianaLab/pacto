// The offline export's data (#600, phase M11): `pacto doc` writes one contract with request-semantic fixtures
// (window.__PACTO_STATIC__) for the legacy /api/services* reads and no /api/fleet/* read. A host that answers
// capabilities.fleet false is such a host: the router sends its service and contract addresses here, and this module
// maps the legacy ServiceDetails onto the models the ported service and contract pages already draw. What a single
// contract cannot say (runtime, consumers, history, the Audit log) stays empty and the answer says it is partial.
import { api } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import type { Route } from '../../router.ts';
import type { CodeSpec } from '../../ui.svelte.ts';
import { complianceTone } from '../../kit/kit.ts';
import { envsOf, type ContractModel, type Dep, type ServiceModel } from './entity.ts';

type Details = components['schemas']['ServiceDetails'];

// One contract is never the whole picture: every offline answer is partial and carries no snapshot time.
const META = { completeness: 'partial' };
const NONE = { page: null, objs: [] as string[], label: '' };

const depsOf = (d: Details): Dep[] => (d.dependencies ?? []).map((x) => ({
  name: x.name, ext: !!x.external, required: x.required, compatibility: x.compatibilityUnknown ? '' : x.compatibility ?? '',
  rangeStatus: 'unknown', recon: 'declared',
}));

// The Code view of an export: the export carries the contract's reading, not its document, so the view says where it is.
const codeOf = (d: Details): CodeSpec => ({
  title: `${d.name} ${d.version}`.trim(), ref: d.resolvedRef || d.name, cmd: `pacto doc ${d.resolvedRef || d.name}`, mcp: 'pacto_check',
  files: [{ name: 'pacto.yaml', kind: 'static export', text: `# A static export of ${d.name} ${d.version}.\n# Its contract document is in the bundle the export was written from.` }],
});

const envs = (d: Details) => envsOf({ environments: { items: d.environments ?? [], total: d.environments?.length ?? 0 } } as never);

export function offlineService(d: Details): ServiceModel {
  return {
    kind: 'service', name: d.name, key: d.name, team: d.owner?.team ?? '', domain: d.domain ?? '', version: d.version, summary: d.summary ?? '',
    contacts: (d.owner?.contacts ?? []).map((c) => ({ type: c.type, value: c.value, purpose: c.purpose ?? '' })), contactsTruncated: false,
    status: null, state: complianceTone(d.contractStatus), meta: META,
    callers: { key: 'service.callers', object: d.name }, callerDress: {}, hiddenConsumers: 0, deps: depsOf(d), targets: [], completeness: [], sources: [{ key: d.source, label: d.source, status: 'unknown' }],
    capabilities: [], limitations: [], offering: d.offering, problems: [], problemsTotal: 0, code: codeOf(d),
    envs: envs(d), envTotal: d.environments?.length ?? 0, claims: [], sbom: null, aud: NONE, wins: [],
    workload: '', observed: null, stages: null, ladders: null, runs: null, budgets: null, cost: null, obsUrl: '', security: null,
  };
}

export function offlineContract(d: Details): ContractModel {
  const v = d.validation;
  return {
    kind: 'contract', name: d.name, version: d.version, revKey: `${d.name}@${d.version}`, current: true, valid: !!v?.valid, meta: META, status: null,
    team: d.owner?.team ?? '', digest: '', pactoVersion: '', completeness: [], contacts: [], contactsTruncated: true,
    ifaces: (d.interfaces ?? []).map((i) => ({ name: i.name, type: i.type, ref: i.contractFile ?? '', visibility: i.visibility ?? '', ops: i.endpoints ? i.endpoints.length : null })),
    deps: depsOf(d), hiddenDeps: 0,
    operations: (d.interfaces ?? []).flatMap((i) => (i.endpoints ?? []).map((e) => ({ iface: i.name, method: e.method.toUpperCase(), path: e.path, summary: e.summary ?? '', mutating: !/^(GET|HEAD|OPTIONS)$/i.test(e.method) }))),
    configs: (d.configurations ?? []).map((c) => ({ name: c.name ?? '', ref: c.ref ?? '', schema: c.schema ?? '', required: false })),
    findings: [...(v?.errors ?? []).map((f) => ({ severity: 'error', ...f })), ...(v?.warnings ?? []).map((f) => ({ severity: 'warning', ...f }))].map((f) => ({ severity: f.severity, code: f.code, path: f.path, message: f.message })),
    stages: (d.stages ?? []).map((s) => ({ name: s.name, status: s.status })),
    readiness: d.readiness ? { score: d.readiness.score, minScore: d.readiness.minScore, expires: d.readiness.expires, expired: d.readiness.expired } : null,
    metadata: Object.entries(d.metadata ?? {}).map(([key, value]) => ({ key, value })), history: null, code: codeOf(d),
    envs: envs(d), envTotal: d.environments?.length ?? 0,
    keys: (d.configurations ?? []).flatMap((c) => (c.values ?? []).map((x) => ({ key: x.key, block: c.name ?? '', value: x.value, secretRef: /^\$\{[^}]+\}$/.test(x.value) }))),
    // a static export reads no configuration schema: its keys list names the values only
    props: (d.configurations ?? []).flatMap((c) => (c.values ?? []).map((x) => ({ key: x.key, block: c.name ?? '', type: '', def: '', required: false, description: '', secretRef: /^\$\{[^}]+\}$/.test(x.value) ? x.value : '' }))),
    prov: { source: d.source, sig: null, ownerRight: null, signers: [], referrers: null, referrersWhy: 'A static export carries no bundle', checkedAt: '', sbom: null },
    breaks: (d.breaks ?? []).flatMap((b) => (b.consumers ?? []).map((consumer) => ({ reason: b.reason, consumer, expires: b.expires ?? '' }))), breaksHidden: 0,
    accepted: [], fields: null, fieldsHidden: 0, aud: NONE,
    // a static export reads no acceptance records, targets or bundle: unknown, never none
    acceptedBreaks: null, acceptedBreaksHidden: 0, acceptedWhy: 'A static export carries no bundle',
    workload: '', observed: [], state: null, capabilities: [], checks: [], policies: [], limitations: [], limitationsTotal: 0, publish: null,
  };
}

// load serves services/<name>, services/<name>/contract and services/<name>/v/<version> from the legacy reads.
export async function load(r: Route) {
  const [, name = '', sub, ver] = r.seg;
  const base = { noun: 'service', name };
  const d = await (sub === 'v' && ver ? api.serviceAtVersion(name, ver) : api.service(name)).catch(() => null);
  if (!d) return { ...base, candidates: [] };
  return { ...base, model: sub === 'contract' || sub === 'v' ? offlineContract(d) : offlineService(d) };
}
