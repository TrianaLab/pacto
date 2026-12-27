// "Learn more" (release C backlog, maintainer 2026-12-17 12:15): every screen and every builder level links to its exact
// section of the docs, versioned to the installed release. The dashboard never embeds the docs. The pages are the reader
// jobs of the docs cut (#652); docs.test.ts fails when a section named here is missing from docs/ and not listed as one
// #652 still has to create, and when a level of "Offer to teams" has no screen linking to it.
import { frame } from '../data/frame.svelte.ts';
export type DocRef = { page: string; anchor: string; about: string };
const ref = (page: string, anchor: string, about: string): DocRef => ({ page, anchor, about });

// The five levels of building (composable blocks, "building is choosing how deep to go"), highest first: each is one
// section of its docs page, in the builder's order.
// R4-24 (RC42): every section is one the published docs hold today (docs.test.ts fails a page missing from docs/ or from
// the mkdocs nav, and an anchor missing from its page); '' is the page itself
const K8S = 'integrations/kubernetes/';
export const LEVELS = {
  service: ref('developers.md', '3-define-the-contract', 'describing a service'),
  offering: ref('platform-offerings.md', '', 'offerings'),
  interface: ref('interfaces-and-adapters.md', '', 'interfaces'),
  adapter: ref('interfaces-and-adapters.md', 'how-a-provision-picks-the-adapter', 'adapters'),
  producer: ref('producers.md', '', 'producers and their scope'),
} as const;
export const GOLDEN_PATH = ref('golden-paths.md', '', 'golden paths');

// a route's first segment (Build's second) to its section; a route not named here reads its area's page
const OWNERS = ref('operational-graph-reference.md', 'ownership-and-the-canonical-owner-key', 'owners and teams');
const SOURCES = ref('any-platform.md', '', 'data sources');
const BY_ROUTE: Record<string, DocRef> = {
  '': ref('fleet-map.md', '', 'how Pacto sees your platform'),
  services: ref('dashboard-service-page.md', '', 'the service page'), teams: OWNERS, owners: OWNERS, people: OWNERS,
  domains: ref('operational-graph-reference.md', 'business-domains', 'domains'),
  externals: ref('dashboard-service-page.md', 'found-running-and-external-systems', 'external systems'), targets: ref(K8S + 'delivery-environments.md', 'where-a-service-runs', 'environments'),
  changes: ref('impact-what-if.md', 'in-the-dashboard', 'who a change affects'), vulnerabilities: ref('vulnerabilities.md', '', 'vulnerabilities'),
  offerings: LEVELS.offering, 'golden-paths': GOLDEN_PATH, interfaces: LEVELS.interface, adapters: LEVELS.adapter, producers: LEVELS.producer,
  build: ref('building-blocks.md', '', 'the levels of building'), 'build/offer': LEVELS.offering, 'build/path': ref(K8S + 'delivery-environments.md', 'the-installation-ladder', 'ladders and gates'),
  'build/new': LEVELS.offering, 'build/service': LEVELS.service, 'build/catalog': LEVELS.producer, delivery: ref(K8S + 'delivery.md', '', 'delivering a change'),
  stages: ref(K8S + 'delivery-status.md', 'where-each-stage-stands', 'Stages'), metrics: ref('measure-what-pacto-does.md', 'read-the-metrics-page', 'metrics'),
  sources: SOURCES, clusters: ref('multi-cluster.md', 'join-a-cluster-through-the-registry', 'clusters'), repositories: SOURCES,
  audit: ref(K8S + 'delivery-records.md', 'history-blame-and-undo', 'the audit log'), settings: ref(K8S + 'settings.md', '', 'settings'),
};

// docsFor: the section a page links to, by its address (#/build/offer/postgresql reads build/offer)
// R5-30 (RC58): a create flow links to the docs of what it creates (?goal=): agent access to how agents are given access,
// a golden path to golden paths, never to offerings
const BY_GOAL: Record<string, DocRef> = { agent: ref('mcp-integration.md', 'pick-what-the-agent-may-do', 'agent access'), 'golden-path': GOLDEN_PATH };
export function docsFor(hash: string): DocRef {
  const seg = hash.split('?')[0].replace(/^#\/?/, '').split('/');
  const goal = seg[0] === 'build' && seg[1] === 'new' ? new URLSearchParams(hash.split('?')[1] ?? '').get('goal') ?? '' : '';
  return BY_GOAL[goal] || (seg[0] === 'settings' && seg[1] === 'agents' && BY_GOAL.agent) || (seg[0] === 'build' && BY_ROUTE[`build/${seg[1]}`]) || BY_ROUTE[seg[0]] || BY_ROUTE[''];
}
export const routeDocs = () => [...Object.values(BY_ROUTE), ...Object.values(BY_GOAL)];

// docsHref: the section in the docs of the installed release: docs is the release the server names (health docs, R15-fields:
// the version of a release, latest for any other build), never a version shape judged here
export function docsHref(r: DocRef, docs: string): string {
  return `https://pacto.run/${docs || 'latest'}/${r.page.replace(/(^|\/)index\.md$/, '$1').replace(/\.md$/, '/')}${r.anchor ? '#' + r.anchor : ''}`;
}
// docsAt (R8-36): the one docs-version source for every docs link a page writes: the installed release's docs, the same
// version Learn more opens. docs.test.ts fails a pacto.run address written anywhere else.
export const docsAt = (page: string, anchor = ''): string => docsHref(ref(page, anchor, ''), frame.docs);
