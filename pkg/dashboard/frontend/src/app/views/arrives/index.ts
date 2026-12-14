// The area module the router loads for build, settings, vulnerabilities and repositories (#600, M10): the
// router lines for each, drawing its view with what data/api/arrives.ts read for the address. Build is its home (#/build)
// and four pages: Path to production (with its canvas, #452 Lane M), Offer something, Golden paths and Advanced (#600 M16 phase 9), with the page of one
// offering and of one golden path, where each is changed (#600 M16 phase 13b-2: Build builds, Offerings consumes).
import ViewBuild from './ViewBuild.svelte';
import BuildPath from './BuildPath.svelte';
import BuildCanvas from './BuildCanvas.svelte';
import BuildOffer from './BuildOffer.svelte';
import BuildGolden from './BuildGolden.svelte';
import BuildOfferPage from './BuildOfferPage.svelte';
import BuildGoldenPage from './BuildGoldenPage.svelte';
import BuildAdvanced from './BuildAdvanced.svelte';
import CfView from './CfView.svelte';
import ViewRegistry from './ViewRegistry.svelte';
import ViewSettings from './ViewSettings.svelte';
import ViewVuln from './ViewVuln.svelte';
import ViewRepo from './ViewRepo.svelte';
import { page, type Route } from '../../router.ts';
import { readInterfaces } from '../../data/api/canonical.ts';
import { soft } from '../../data/core.ts';
import { api } from '../../../lib/api.ts';
import { catalogWithFacts, offeringPage, goldenPathPage, myServices } from '../../data/api/offerings.ts';
import { goalOf, readMap, readBuildPage, readCreatePage, readRegistryPage, readSettingsPage, readVulnPage, readRepoPage } from '../../data/api/arrives.ts';

const build = (b?: string) => (r: Route) => r.seg[0] === 'build' && (b === undefined || r.seg[1] === b);
const top = (a: string) => (r: Route) => r.seg[0] === a;
const cat = () => soft(catalogWithFacts());
// the page of one offering or golden path: build/<page>/<name>
const one = (b: string) => (r: Route) => build(b)(r) && !!r.seg[2];
const nm = (r: Route) => r.seg[2] ?? '';

export const pages = [
  page({ match: (r) => build('new')(r) && !!goalOf(r.query), view: CfView, load: readCreatePage }),
  page({ match: build('registry'), view: ViewRegistry, load: readRegistryPage }),
  page({ match: build('canvas'), view: BuildCanvas, load: async () => { const [map, c, at, svcs, ents] = await Promise.all([readMap(), cat(), soft(api.blockAttachments()), soft(api.blockList({ kind: 'service', pageSize: 200 })), soft(api.fleetEntities({ kinds: ['service'], limit: 500 }))]); return { map, cat: c, pairs: at ? at.pairs ?? [] : null, refs: Object.fromEntries((svcs?.blocks ?? []).map((b) => [b.name, b.ref])), owners: Object.fromEntries((ents?.entities ?? []).filter((e) => e.owner).map((e) => [e.label, e.owner!])) }; } }),
  page({ match: build('path'), view: BuildPath, load: async () => { const [map, c, inbox] = await Promise.all([readMap(), cat(), soft(api.deliveryInbox({}))]); return { map, cat: c, ladder: inbox?.ladder ?? null }; } }),
  page({ match: one('offer'), view: BuildOfferPage, load: async (r) => { const [p, map, mine] = await Promise.all([offeringPage(nm(r)), readMap(), myServices()]); return { page: p, map, mine, name: nm(r) }; } }),
  page({ match: one('golden-paths'), view: BuildGoldenPage, load: async (r) => { const [gp, map] = await Promise.all([goldenPathPage(nm(r)), readMap()]); return { gp, map, name: nm(r) }; } }),
  page({ match: build('offer'), view: BuildOffer, load: async () => { const [c, ifaces] = await Promise.all([cat(), readInterfaces()]); return { cat: c, ifaces }; } }),
  page({ match: build('golden-paths'), view: BuildGolden, load: async () => ({ cat: await cat() }) }),
  page({ match: build('advanced'), view: BuildAdvanced, load: readBuildPage }),
  page({ match: build(), view: ViewBuild, load: readBuildPage }),
  page({ match: top('settings'), view: ViewSettings, load: readSettingsPage }),
  page({ match: top('vulnerabilities'), view: ViewVuln, load: readVulnPage }),
  page({ match: top('repositories'), view: ViewRepo, load: readRepoPage }),
];
