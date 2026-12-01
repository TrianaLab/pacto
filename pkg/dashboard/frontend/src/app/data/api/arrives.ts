// The routes that arrive with other stories (#600, phase M10): Build (its map, Code mode, the create flow, the registry
// and the environments), the first-run page, Settings, a vulnerability and a repository. Each page draws the mockup's
// frame and what the API answers today; every control the API cannot back yet shows the arrives-with block, which names
// the story that brings it in product words. Nothing is seeded: a read that fails leaves its figure unknown.
import { api } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import { cached } from '../core.ts';
import { graphOf, type Rung, type Ladder } from './delivery.ts';
import { catalog, type Catalog } from './offerings.ts';
import type { Route } from '../../router.ts';

export type Arrival = { story: string; text: string; hint: string };

// One arrives-with state per capability. story is the owning story's plan id, kept in data-arrives for the suite and the
// waivers; the reader sees the product words.
export const ARRIVES = {
  blocks: { story: '510-S10', text: 'Blocks arrive with the platform builder', hint: 'Until then, you compose your platform in your contracts and Pacto reads it here.' },
  draft: { story: '510-S10', text: 'Editing the platform map arrives with the platform builder', hint: 'Until then, the map is read-only: you change it in your contracts.' },
  create: { story: '510-S10', text: 'Creating blocks arrives with the platform builder', hint: 'Until then, you add offerings, environments and gates in your contracts and Pacto reads them.' },
  ladders: { story: '510-S10', text: 'Editing ladders arrives with the platform builder', hint: 'Until then, your Stages declare the promotion order and Pacto reads it.' },
  history: { story: '510-S10', text: 'Signed block history arrives with the platform builder', hint: 'Until then, the Audit log lists every artifact Pacto stored.' },
  adoption: { story: '511-S9', text: 'Moving Argo CD and Flux objects to OCI arrives with the declarative platform update', hint: 'Until then, your GitOps tools keep reading from Git.' },
  settings: { story: '511-S9', text: 'Settings arrive with the declarative platform update', hint: 'Until then, you change the chart values of your Pacto installation with Helm.' },
  agents: { story: '511-S9', text: 'Agent access documents arrive with the declarative platform update', hint: 'Until then, agents use the scope of the token they connect with.' },
  security: { story: '515-S15', text: 'Vulnerability answers arrive with the security lens', hint: 'Until then, Pacto does not match advisories to the images that run.' },
  repositories: { story: '508-S9', text: 'Repository pages arrive with the repository catalog', hint: 'Until then, each service page names the repository its contract comes from.' },
} as const satisfies Record<string, Arrival>;
export type ArrivalKey = keyof typeof ARRIVES;

// The mockup's create goals and steps: the same words, each goal a kind of block.
export const CF_GOALS: [goal: string, label: string, what: string, kind: string][] = [
  ['offer', 'Offer something to teams', 'a database, bucket, queue or route teams can request', 'offering'],
  ['environment', 'Add an environment', 'a place services run, like staging, with its place in the order', 'environment'],
  ['gate', 'Control promotions', 'rules a change must pass before it reaches an environment', 'policy'],
  ['golden-path', 'Start new services from a template', 'a ready repository with the offerings it needs', 'golden-path'],
  ['agent', 'Let agents act', 'what agents may read or do, and who approves', 'agent-access'],
  ['source', 'Connect a tool', 'a cluster, registry, CI or delivery system Pacto reads', 'source'],
];
export const CF_STEPS = ['What', 'Choices', 'Where and who', 'Review and publish'];
export const cfHref = (goal: string, step: number | string) => '#/build/new?' + new URLSearchParams({ goal, step: String(step) }).toString();
export const goalOf = (q: URLSearchParams) => CF_GOALS.find((g) => g[0] === q.get('goal'));
// the step a create route shows: 1 to 4, anything else is the first
export const stepOf = (q: URLSearchParams) => Math.max(1, Math.min(4, Number(q.get('step')) || 1));

// From GitOps to OCIOps, the mockup's comparison: product copy, no data.
export const OCIOPS: [what: string, git: string, oci: string][] = [
  ['Source of truth', 'a Git repository', 'your OCI registry'], ['Change', 'a commit or pull request', 'a signed publish through the gate'],
  ['Review', 'pull request review', 'impact preview and approval in the Inbox'], ['History', 'git log', 'signed OCI history with referrers'],
  ['Rollback', 'git revert', 'promote a previous signed version'], ['Access', 'Git write tokens', 'registry read and signed records; Pacto never needs Git write'],
];

type Installation = components['schemas']['Fleet.Installation'];
type Registry = components['schemas']['Auditlog.RegistryState'];
type Count = components['schemas']['Auditlog.Count'];

export type Envs = { names: string[]; tiers: Record<string, string>; asOf: string; completeness: string } | null;
export type Offering = { name: string; href: string };
export type Offerings = { items: Offering[]; count: number; asOf: string; completeness: string } | null;
export type RegistryData = { registries: Registry[]; kinds: Count[]; total: number; hidden: number; asOf: string; completeness: string } | null;
export type Found = { services: number; inferred: number; goldenPaths: number; providers: { name: string; status: string }[]; asOf: string; completeness: string } | null;
export type Fact = { label: string; value: string; provenance: string; source: string; completeness: string };

// A read that fails is unknown: the page says so instead of failing whole.
const soft = <T>(p: Promise<T>): Promise<T | null> => p.catch(() => null);

export const readEnvs = (): Promise<Envs> => cached('arr:envs', () => soft(api.deliveryEnvironments({}).then((e) => ({ names: e.environmentNames ?? [], tiers: e.environmentTiers ?? {}, asOf: e.asOf, completeness: e.completeness }))));
export const readOfferings = (): Promise<Offerings> => cached('arr:offerings', () => soft(api.fleetEntities({ kinds: ['offering'], limit: 50 }).then((l) => ({
  items: (l.entities ?? []).map((e) => ({ name: e.label, href: '#/offerings/' + encodeURIComponent(e.key) })), count: l.count, asOf: l.meta.asOf, completeness: l.meta.completeness,
}))));
export const readRegistry = (): Promise<RegistryData> => cached('arr:registry', () => soft(api.audit({ limit: 1 }).then((a) => ({
  registries: a.registries ?? [], kinds: a.facets?.kinds ?? [], total: a.total, hidden: a.hidden, asOf: a.asOf ?? '', completeness: a.completeness,
}))));
export const readFound = (): Promise<Found> => cached('arr:found', async () => {
  const [o, p] = await Promise.all([soft(api.fleetOverview()), soft(api.fleetProviders())]);
  if (!o) return null;
  return { services: o.summary.services, inferred: o.summary.inferredServices, goldenPaths: o.summary.goldenPaths, providers: (p?.providers ?? []).map((x) => ({ name: x.name, status: x.status })), asOf: o.meta.asOf, completeness: o.meta.completeness };
});

// The platform map (#600, M10b): the mockup's metro builder over the environments read. Stations are environments, each
// ladder a line through them in promotion order, the gates on each step; the palette lists the gate types the ladders hold
// and the offerings and golden paths of the catalog. Where an offering is available per environment is no read yet
// (515-S13): the map never draws a guess.
export type MapGate = { type: string; label: string; steps: number };
export type PlatformMap = { rungs: Rung[]; ladders: Ladder[]; gates: MapGate[]; asOf: string; completeness: string } | null;
export function mapOf(env: Parameters<typeof graphOf>[0]): NonNullable<PlatformMap> {
  const { rungs, ladders } = graphOf(env);
  const gates = new Map<string, MapGate>();
  for (const l of ladders) for (const gs of Object.values(l.gates)) for (const g of gs) {
    const m = gates.get(g.type) ?? { type: g.type, label: g.label, steps: 0 };
    m.steps++;
    gates.set(g.type, m);
  }
  return { rungs, ladders, gates: [...gates.values()], asOf: env.asOf, completeness: env.completeness };
}
export const readMap = (): Promise<PlatformMap> => cached('arr:map', () => soft(api.deliveryEnvironments({}).then(mapOf)));
export const readCatalog = (): Promise<Catalog | null> => soft(catalog());

// The platform map as declarations: one Ladder document with every line, its stations and the gates on each step, all
// values from the read. Code mode shows it and Preview the impact plans it.
export function mapYaml(m: NonNullable<PlatformMap>): string {
  const q = (v: string) => (/^[a-z0-9][a-z0-9.-]*$/.test(v) ? v : JSON.stringify(v));
  const lines = ['apiVersion: pacto.trianalab.io/v1alpha1', 'kind: Ladder', 'metadata:', '  name: platform-map', 'spec:', '  environments:'];
  for (const r of m.rungs) lines.push(`    - name: ${q(r.name)}`);
  lines.push(m.ladders.length ? '  ladders:' : '  ladders: []');
  for (const l of m.ladders) {
    lines.push(`    - name: ${q(l.name)}`, `      path: [${l.path.map(q).join(', ')}]`);
    const g = Object.entries(l.gates).filter(([, v]) => v.length);
    if (g.length) { lines.push('      gates:'); for (const [k, v] of g) lines.push(`        "${k.replace('>', ' -> ')}": [${v.map((x) => q(x.type)).join(', ')}]`); }
  }
  return lines.join('\n') + '\n';
}

// The installation as the host reads it, one fact per row with where Pacto learned it. A fact the host has not read is
// unknown, never a default.
export function factsOf(i: Installation | null | undefined): Fact[] {
  if (!i) return [];
  const row = (label: string, value: string | null | undefined, f: { provenance: string; source: string; completeness: string }) => ({ label, value: value || 'unknown', provenance: f.provenance, source: f.source, completeness: f.completeness });
  return [
    row('profile', i.profile.value?.join(', '), i.profile),
    row('registry', i.registry.value, i.registry),
    row('delivery', i.delivery.enabled == null ? '' : i.delivery.enabled ? 'served' : 'not served', i.delivery),
    row('provisioning', i.provisioning.engine === 'unknown' ? '' : i.provisioning.engine, i.provisioning),
    row('MCP endpoint', i.mcp.served ? 'served' : 'not served', i.mcp),
  ];
}
export const readInstallation = (): Promise<Fact[] | null> => cached('arr:install', () => soft(api.capabilities().then((c) => factsOf(c.installation))));

// The page's read, by address. Vulnerabilities and repositories read nothing yet: their answers arrive with their stories.
export async function load(r: Route): Promise<Record<string, unknown>> {
  const [a, b] = r.seg;
  if (a === 'build' && !b) { const [map, cat] = await Promise.all([readMap(), readCatalog()]); return { map, cat }; }
  if (a === 'build' && b === 'new') return r.query.get('goal') === 'offer' ? { offerings: await readOfferings() } : {};
  if (a === 'build' && b === 'registry') return { registry: await readRegistry() };
  if (a === 'build' && b === 'environments') return { envs: await readEnvs() };
  if (a === 'welcome') return { found: await readFound() };
  if (a === 'settings') return { facts: await readInstallation() };
  return {};
}
