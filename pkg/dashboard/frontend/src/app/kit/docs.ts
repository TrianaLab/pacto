// "Learn more" (release C backlog, maintainer 2026-12-17 12:15): every screen and every builder level links to its exact
// section of the docs, versioned to the installed release. The dashboard never embeds the docs. The pages are the reader
// jobs of the docs cut (#652); docs.test.ts fails when a section named here is missing from docs/, and when a level of
// Offer to teams has no screen linking to it.
import { frame } from '../data/frame.svelte.ts';
import POSITIONING from '../../lib/generated/positioning.json' with { type: 'json' };
export type DocRef = { page: string; anchor: string; about: string };
const ref = (page: string, anchor: string, about: string): DocRef => ({ page, anchor, about });

// The five levels of building (composable blocks, "building is choosing how deep to go"), highest first: each is one
// section of its docs page, in the builder's order.
// R4-24 (RC42): every section is one the published docs hold today (docs.test.ts fails a page missing from docs/ or from
// the mkdocs nav, and an anchor missing from its page); '' is the page itself
const K8S = 'integrations/kubernetes/';
export const LEVELS = {
  service: ref('developers.md', 'service', 'describing a service'),
  offering: ref('offer-to-teams.md', 'offering', 'offerings'),
  interface: ref('offer-to-teams.md', 'interface', 'interfaces'),
  adapter: ref('offer-to-teams.md', 'adapter', 'adapters'),
  producer: ref('offer-to-teams.md', 'producer-and-scope', 'producers and their scope'),
} as const;
export const GOLDEN_PATH = ref('offer-to-teams.md', 'golden-path', 'golden paths');

// a route's first segment (Build's second) to its section; a route not named here reads its area's page
const OWNERS = ref('operational-graph-reference.md', 'ownership-and-the-canonical-owner-key', 'owners and teams');
const SOURCES = ref('any-platform.md', '', 'data sources');
const BY_ROUTE: Record<string, DocRef> = {
  '': ref('impact-what-if.md', 'the-headline-figures', 'how Pacto sees your platform'),
  services: ref('investigate-a-problem.md', 'the-service-page', 'the service page'), teams: OWNERS, owners: OWNERS, people: OWNERS,
  domains: ref('operational-graph-reference.md', 'business-domains', 'domains'),
  externals: ref('operational-graph-reference.md', 'claim-an-external-system', 'external systems'), targets: ref(K8S + 'delivery-setup.md', 'where-a-service-runs', 'environments'),
  changes: ref('impact-what-if.md', 'what-if-it-changes-goes-down-or-is-removed', 'who a change affects'), vulnerabilities: ref('operational-graph-reference.md', 'vulnerabilities', 'vulnerabilities'),
  offerings: LEVELS.offering, 'golden-paths': GOLDEN_PATH, interfaces: LEVELS.interface, adapters: LEVELS.adapter, producers: LEVELS.producer,
  build: ref('how-pacto-works.md', 'levels', 'the levels of building'), 'build/offer': LEVELS.offering, 'build/path': ref(K8S + 'delivery-setup.md', 'the-installation-ladder', 'ladders and gates'),
  'build/new': LEVELS.offering, 'build/service': LEVELS.service, 'build/catalog': LEVELS.producer, delivery: ref('how-pacto-works.md', 'stages-and-records', 'delivering a change'),
  stages: ref(K8S + 'delivery-operations.md', 'status-and-why', 'Stages'), metrics: ref('investigate-a-problem.md', 'measure-what-pacto-does', 'metrics'),
  sources: SOURCES, clusters: ref('multi-cluster.md', 'member-clusters', 'clusters'), repositories: SOURCES,
  audit: ref(K8S + 'delivery-setup.md', 'history-blame-and-undo', 'the audit log'), settings: ref(K8S + 'installation.md', 'change-settings', 'settings'),
};

// docsFor: the section a page links to, by its address (#/build/offer/postgresql reads build/offer)
// R5-30 (RC58): a create flow links to the docs of what it creates (?goal=): agent access to how agents are given access,
// a golden path to golden paths, never to offerings
const BY_GOAL: Record<string, DocRef> = { agent: ref('mcp-integration.md', 'agents-propose-people-decide', 'agent access'), 'golden-path': GOLDEN_PATH };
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

// doorLinks: the two doors every entry point offers (pkg/positioning, product review #706, section 2), in the installed
// release's docs, the version Learn more opens on the same line (cold test W14: one opened latest, the other 4.6.1)
export const doorLinks = (): { label: string; href: string }[] => POSITIONING.doors.map((d) => ({ label: d.label, href: docsAt(d.page, d.anchor) }));
