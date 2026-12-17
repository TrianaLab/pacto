// "Learn more" (release C backlog, maintainer 2026-12-17 12:15): every screen and every builder level links to its exact
// section of the docs, versioned to the installed release. The dashboard never embeds the docs. The pages are the reader
// jobs of the docs cut (#652); docs.test.ts fails when a section named here is missing from docs/ and not listed as one
// #652 still has to create, and when a level of "Offer a building block to teams" has no screen linking to it.
export type DocRef = { page: string; anchor: string; about: string };
const ref = (page: string, anchor: string, about: string): DocRef => ({ page, anchor, about });

// The five levels of building (composable blocks, "building is choosing how deep to go"), highest first: each is one
// section of its docs page, in the builder's order.
export const LEVELS = {
  service: ref('developers.md', 'service', 'describing a service'),
  offering: ref('offer-a-building-block.md', 'offering', 'offerings'),
  interface: ref('offer-a-building-block.md', 'interface', 'interfaces'),
  adapter: ref('offer-a-building-block.md', 'adapter', 'adapters'),
  producer: ref('offer-a-building-block.md', 'producer-and-scope', 'producers and their scope'),
} as const;
export const GOLDEN_PATH = ref('offer-a-building-block.md', 'golden-path', 'golden paths');

// a route's first segment (Build's second) to its section; a route not named here reads its area's page
const BY_ROUTE: Record<string, DocRef> = {
  '': ref('how-pacto-works.md', 'see-your-platform', 'how Pacto sees your platform'),
  services: LEVELS.service, teams: ref('how-pacto-works.md', 'owners', 'owners and teams'), owners: ref('how-pacto-works.md', 'owners', 'owners and teams'),
  people: ref('how-pacto-works.md', 'owners', 'owners and teams'), domains: ref('how-pacto-works.md', 'domains', 'domains'),
  externals: ref('any-platform.md', 'external-systems', 'external systems'), targets: ref('how-pacto-works.md', 'environments', 'environments'),
  changes: ref('impact-what-if.md', 'see-who-a-change-affects', 'who a change affects'), vulnerabilities: ref('investigate-a-problem.md', 'vulnerabilities', 'vulnerabilities'),
  offerings: LEVELS.offering, 'golden-paths': GOLDEN_PATH, interfaces: LEVELS.interface, adapters: LEVELS.adapter, producers: LEVELS.producer,
  build: ref('how-pacto-works.md', 'levels', 'the levels of building'), 'build/offer': LEVELS.offering, 'build/path': ref('integrations/kubernetes/delivery-operations.md', 'ladders', 'ladders and gates'),
  'build/new': LEVELS.offering, delivery: ref('integrations/kubernetes/delivery-operations.md', 'deliver-a-change', 'delivering a change'),
  stages: ref('integrations/kubernetes/delivery-operations.md', 'stages', 'Stages'), metrics: ref('investigate-a-problem.md', 'metrics', 'metrics'),
  sources: ref('any-platform.md', 'data-sources', 'data sources'), clusters: ref('multi-cluster.md', 'clusters', 'clusters'), repositories: ref('any-platform.md', 'data-sources', 'data sources'),
  audit: ref('how-pacto-works.md', 'audit-log', 'the audit log'), settings: ref('integrations/kubernetes/access-and-security.md', 'settings', 'settings'),
};

// docsFor: the section a page links to, by its address (#/build/offer/postgresql reads build/offer)
export function docsFor(hash: string): DocRef {
  const seg = hash.split('?')[0].replace(/^#\/?/, '').split('/');
  return (seg[0] === 'build' && BY_ROUTE[`build/${seg[1]}`]) || BY_ROUTE[seg[0]] || BY_ROUTE[''];
}
export const routeDocs = () => Object.values(BY_ROUTE);

// docsHref: the section in the docs of the installed release (mike publishes every release at /<version>/; a build with
// no release version reads latest)
export function docsHref(r: DocRef, version: string): string {
  const v = /^\d+\.\d+\.\d+$/.test(version) ? version : 'latest';
  return `https://pacto.run/${v}/${r.page.replace(/(^|\/)index\.md$/, '$1').replace(/\.md$/, '/')}#${r.anchor}`;
}
