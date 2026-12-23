// The area module the router loads for build, settings, vulnerabilities and repositories (#600, M10): the
// router lines for each, drawing its view with what data/api/arrives.ts read for the address. Build is its home (#/build)
// and its three doors (maintainer, 2026-12-17): A service (the service builder), The platform (Path to production) and
// The catalog, plus Advanced, with the page of one offering and of one golden path, where each is changed (#600 M16
// phase 13b-2: Build builds, Offerings consumes).
import ViewBuild from './ViewBuild.svelte';
import BuildPath from './BuildPath.svelte';
import ServiceBuilder from './ServiceBuilder.svelte';
import BuildCatalog from './BuildCatalog.svelte';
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
export const SETTINGS_TABS = ['people', 'agents', 'connections', 'safety', 'advanced'];
const top = (a: string) => (r: Route) => r.seg[0] === a;
const cat = () => soft(catalogWithFacts());
// the page of one offering or golden path: build/<page>/<name>
const one = (b: string) => (r: Route) => build(b)(r) && !!r.seg[2];
const nm = (r: Route) => r.seg[2] ?? '';

export const pages = [
  page({ match: (r) => build('new')(r) && !!goalOf(r.query), view: CfView, load: readCreatePage }),
  page({ match: build('registry'), view: ViewRegistry, load: readRegistryPage }),
  page({ match: build('service'), view: ServiceBuilder, load: async (r) => ({ svc: nm(r) }) }),
  page({ match: build('path'), view: BuildPath, load: async () => { const [map, c, inbox] = await Promise.all([readMap(), cat(), soft(api.deliveryInbox({}))]); return { map, cat: c, ladder: inbox?.ladder ?? null }; } }),
  page({ match: one('offer'), view: BuildOfferPage, load: async (r) => { const [p, map, mine] = await Promise.all([offeringPage(nm(r)), readMap(), myServices()]); return { page: p, map, mine, name: nm(r) }; } }),
  page({ match: one('golden-paths'), view: BuildGoldenPage, load: async (r) => { const [gp, map] = await Promise.all([goldenPathPage(nm(r)), readMap()]); return { gp, map, name: nm(r) }; } }),
  page({ match: build('catalog'), view: BuildCatalog, load: async () => { const [c, ifaces] = await Promise.all([cat(), readInterfaces()]); return { cat: c, ifaces }; } }),
  page({ match: build('advanced'), view: BuildAdvanced, load: readBuildPage }),
  page({ match: build(), view: ViewBuild, load: readBuildPage }),
  // R4-17 (RC52): a Settings tab the address names that Settings has not is the one NotFound, never the first tab silently
  page({ match: top('settings'), view: ViewSettings, load: readSettingsPage, missing: (_, r) => (r.seg[1] && !SETTINGS_TABS.includes(r.seg[1]) ? { kind: 'Settings tab', name: r.seg[1], back: ['Settings', '#/settings'] } : null) }),
  page({ match: top('vulnerabilities'), view: ViewVuln, load: readVulnPage }),
  page({ match: top('repositories'), view: ViewRepo, load: readRepoPage }),
];
