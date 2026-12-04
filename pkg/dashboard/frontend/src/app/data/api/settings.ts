// The mockup's settings (SETG, setRow, setCode; #600, build-07): Pacto's chart values in the mockup's groups, each with
// its label, help and control. The values come from the installation facts the host reads (capabilities); a value
// the host does not read is unknown, never the chart default. Changing a value arrives with the settings kind of the
// declarative platform update (511-S9), so every row is read-only until then.
import type { components } from '../../../lib/generated/schema';

type Installation = components['schemas']['Fleet.Installation'];
export type SetCtl = { type: 'enum' | 'bool' | 'num' | 'ref' | 'chips' | 'multi' | 'currency'; values?: string[]; labels?: Record<string, string>; unit?: string };
export type SetItem = { key: string; label: string; help: string; ctl: SetCtl; sens?: boolean; secret?: boolean };
export type SetGroup = { k: string; t: string; q: string; own?: { text: string; href: string; link: string }; items: SetItem[] };
export type SetValue = { v: string | null; prov: string; tip: string };

const days = (n: number) => `${n} ${n === 1 ? 'day' : 'days'}`;
export const SETG: SetGroup[] = [
  { k: 'profile', t: 'Level', q: 'How much Pacto writes', items: [
    { key: 'profile', label: 'Level', help: 'observe reads and checks; govern also gates promotions and checks conformance, and you apply the snippets it writes; platform also applies: Pacto serves offerings and golden paths and installs producers.', ctl: { type: 'enum', values: ['observe', 'govern', 'platform'] }, sens: true },
    { key: 'scope', label: 'Scope', help: 'Whole cluster reads every namespace; One namespace runs with no cluster-wide permissions (what used to be hardened).', ctl: { type: 'enum', values: ['wholeCluster', 'oneNamespace'], labels: { wholeCluster: 'Whole cluster', oneNamespace: 'One namespace' } }, sens: true }] },
  { k: 'oci', t: 'Registries and OCI', q: 'Where state lives and how it is signed', items: [
    { key: 'registry.url', label: 'Registry', help: 'Every contract, record, block and this settings declaration is an OCI artifact here.', ctl: { type: 'ref' } },
    { key: 'registry.signing.keyless', label: 'Keyless signing', help: 'Sign with the signer\'s OIDC identity instead of a stored key.', ctl: { type: 'bool' }, sens: true },
    { key: 'registry.trustedRoot', label: 'Trusted root', help: 'Which certificate authority and transparency log verify signatures.', ctl: { type: 'enum' }, sens: true },
    { key: 'registry.retentionDays', label: 'Keep superseded versions for', help: 'Older revisions stay pullable this long.', ctl: { type: 'num', unit: 'days' } }] },
  { k: 'identity', t: 'Identity and trust', q: 'Who signs in and who may approve', items: [
    { key: 'oidc.issuers', label: 'OIDC issuers', help: 'People and agents sign in through these issuers.', ctl: { type: 'chips' }, sens: true },
    { key: 'approvals.defaultApprovers', label: 'Default approvers', help: 'Teams that approve when a service names none.', ctl: { type: 'chips' }, sens: true },
    { key: 'approvals.notAuthor', label: 'The author never approves', help: 'Two people for every production change.', ctl: { type: 'bool' }, sens: true },
    { key: 'breakGlass.enabled', label: 'Break glass', help: 'Makes the break-glass operation available. It grants nothing by itself: each grant is requested, approved by a person, time-boxed and recorded.', ctl: { type: 'bool' }, sens: true },
    { key: 'breakGlass.windowMinutes', label: 'Break-glass window', help: 'How long one break-glass grant lasts.', ctl: { type: 'num', unit: 'min' }, sens: true }] },
  { k: 'delivery', t: 'Delivery', q: 'How changes reach production', own: { text: 'Environments, ladders and the gates on them (an impact gate or a readiness minimum before production) belong to the platform map, not to settings.', href: '#/build/environments', link: 'Edit them in Build › Environments' }, items: [
    { key: 'delivery.automaticStaging', label: 'Automatic staging', help: 'Verified changes reach staging with no person.', ctl: { type: 'bool' } }] },
  { k: 'security', t: 'Security', q: 'Which vulnerabilities count and how fresh a scan must be', own: { text: 'Where a vulnerability gate sits belongs to the platform map. The gate reads these two values.', href: '#/build', link: 'The gates on the Build map' }, items: [
    { key: 'vulnerabilities.severityThreshold', label: 'Severity threshold', help: 'Vulnerabilities at or above this severity are open on service pages, on Home and at any vulnerability gate.', ctl: { type: 'enum', values: ['critical', 'high', 'medium'], labels: { critical: 'Critical', high: 'High and above', medium: 'Medium and above' } } },
    { key: 'vulnerabilities.scanMaxAge', label: 'Scan freshness', help: 'A scan older than this reads Unknown (ScanTooOld) and a vulnerability gate waits for a rescan or a person.', ctl: { type: 'enum', values: ['1d', '3d', '7d', '14d', '30d'], labels: { '1d': days(1), '3d': days(3), '7d': days(7), '14d': days(14), '30d': days(30) } } }] },
  { k: 'agents', t: 'Agents and MCP', q: 'What agents may do', own: { text: 'What each agent may do is its agent access: the identities, tools and namespaces in one document per agent, listed under Agents below.', href: '#/build/new?goal=agent&step=1', link: 'New agent access' }, items: [
    { key: 'mcp.enabled', label: 'MCP server', help: 'The dashboard serves MCP at /mcp with the same sign-in.', ctl: { type: 'bool' } },
    { key: 'mcp.requestsPerMinute', label: 'Requests per minute per agent', help: 'Above this an agent gets a retry-after.', ctl: { type: 'num', unit: 'per min' } }] },
  { k: 'integrations', t: 'Integrations', q: 'What Pacto builds on', items: [
    { key: 'integrations.argocd.enabled', label: 'Argo CD', help: 'Read Applications; Stage placements can render as Applications.', ctl: { type: 'bool' } },
    { key: 'integrations.flux.enabled', label: 'Flux', help: 'Read HelmReleases and Kustomizations; a Stage can drive one.', ctl: { type: 'bool' } },
    { key: 'integrations.crossplane.enabled', label: 'Crossplane', help: 'Offerings render as claims; XRDs are found at install.', ctl: { type: 'bool' } },
    { key: 'integrations.backstage.url', label: 'Backstage', help: 'Entity pages link to this catalog.', ctl: { type: 'ref' } },
    { key: 'integrations.backstage.tokenRef', label: 'Backstage token', help: 'A reference to the Secret that holds the token; the value never shows here.', ctl: { type: 'enum' }, sens: true, secret: true },
    { key: 'cost.cloudCosts', label: 'Cloud costs', help: 'Read managed-service bills (AWS cost and usage report, GCP billing export, Azure Cost Management) through OpenCost. Off: managed resources show Unknown.', ctl: { type: 'bool' }, sens: true },
    { key: 'integrations.ci.caller', label: 'pacto-actions version in CI', help: 'The reusable workflow repositories call.', ctl: { type: 'enum', values: ['v1', 'v2'] } }] },
  { k: 'owners', t: 'Owner policy and badges', q: 'Ownership rules and what badges show', items: [
    { key: 'owners.required', label: 'Every contract names an owner', help: 'A contract with no owner fails the check.', ctl: { type: 'bool' } },
    { key: 'owners.sources', label: 'Where owners come from', help: 'Backstage is shown, never used to approve.', ctl: { type: 'multi', values: ['ownerPolicy', 'identityProviderGroups', 'backstage'], labels: { ownerPolicy: 'Owner policy', identityProviderGroups: 'Identity provider groups', backstage: 'Backstage' } } },
    { key: 'badges.public', label: 'Public badges', help: 'Repositories may show a status badge without sign-in.', ctl: { type: 'bool' }, sens: true }] },
  { k: 'advanced', t: 'Advanced', q: 'Resources, replicas and logging', items: [
    { key: 'operator.replicas', label: 'Operator replicas', help: 'One leads; the others wait.', ctl: { type: 'num' } },
    { key: 'operator.resources.memoryMi', label: 'Operator memory', help: 'Requested memory per operator pod.', ctl: { type: 'num', unit: 'Mi' } },
    { key: 'operator.resources.cpuMillicores', label: 'Operator CPU', help: 'Requested CPU per operator pod.', ctl: { type: 'num', unit: 'millicores' } },
    { key: 'dashboard.replicas', label: 'Dashboard replicas', help: 'The dashboard and MCP server.', ctl: { type: 'num' } },
    { key: 'logging.level', label: 'Log level', help: 'debug is verbose; keep info in production.', ctl: { type: 'enum', values: ['error', 'warn', 'info', 'debug'] } },
    { key: 'logging.format', label: 'Log format', help: 'json for collectors, text for people.', ctl: { type: 'enum', values: ['json', 'text'] } }] },
];
export const SETI = SETG.flatMap((g) => g.items);
// an agent proposing one of these gets SettingNeedsPerson
export const SET_PERSON = new Set(['profile', 'scope', 'registry.trustedRoot', 'oidc.issuers', 'approvals.notAuthor', 'breakGlass.enabled', 'breakGlass.windowMinutes', 'integrations.backstage.tokenRef']);

type Fact = { provenance: string; source: string; completeness: string };
const read = (v: string | null, f: Fact): SetValue => ({ v, prov: f.provenance, tip: `${f.provenance}, from ${f.source || 'an unnamed source'}; ${f.completeness}` });
const onOff = (b: boolean | null | undefined) => (b == null ? null : b ? 'on' : 'off');
// The values the host reads, by setting key. A setting the host does not read has no row here: it is unknown.
export function setValuesOf(i: Installation | null | undefined): Record<string, SetValue> {
  if (!i) return {};
  const out: Record<string, SetValue> = {
    profile: read(i.profile.value?.length ? i.profile.value.join(', ') : null, i.profile),
    'registry.url': read(i.registry.value || null, i.registry),
    'mcp.enabled': read(onOff(i.mcp.served), i.mcp),
  };
  // the provisioning engine names Crossplane or another engine; unknown says nothing about Crossplane
  if (i.provisioning.engine !== 'unknown') out['integrations.crossplane.enabled'] = read(i.provisioning.engine === 'crossplane' ? 'on' : 'off', i.provisioning);
  // an applier names the GitOps tool delivery drives; no applier read says nothing about either tool
  for (const [k, re] of [['integrations.flux.enabled', /flux/i], ['integrations.argocd.enabled', /argo/i]] as const)
    if ((i.delivery.appliers ?? []).some((a) => re.test(`${a.manager} ${a.mode}`))) out[k] = read('on', i.delivery);
  return out;
}
export const setShow = (it: SetItem, v: string | null) => (v == null ? 'unknown' : (v.split(', ').map((x) => it.ctl.labels?.[x] ?? x).join(', ') + (it.ctl.unit && v !== 'on' && v !== 'off' ? ' ' + it.ctl.unit : '')));
// The mockup's setCode(): the values as a values.yaml. Only what the host read is written; every other key is commented
// out as unknown, so the file never carries a guessed default.
export function setCode(vals: Record<string, SetValue>): string {
  const out: string[] = ['# Pacto chart values as this installation reads them; a commented key is unknown'];
  let open: string[] = [];
  for (const it of SETI) {
    const parts = it.key.split('.'), leaf = parts.pop()!;
    let same = 0;
    while (same < open.length && same < parts.length && open[same] === parts[same]) same++;
    parts.slice(same).forEach((p, j) => out.push(`${'  '.repeat(same + j)}${p}:`));
    open = parts;
    const x = vals[it.key]?.v;
    const v = x == null ? null : x === 'on' ? 'true' : x === 'off' ? 'false' : /[:\s,#]/.test(x) ? JSON.stringify(x) : x;
    out.push(`${'  '.repeat(parts.length)}${v == null ? `# ${leaf}: unknown` : `${leaf}: ${v}`}`);
  }
  return out.join('\n');
}
