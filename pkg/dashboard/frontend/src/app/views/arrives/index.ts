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
import LevelInterface from './LevelInterface.svelte';
import LevelAdapter from './LevelAdapter.svelte';
import LevelProducer from './LevelProducer.svelte';
import BuildGoldenPage from './BuildGoldenPage.svelte';
import BuildAdvanced from './BuildAdvanced.svelte';
import CfView from './CfView.svelte';
import ViewRegistry from './ViewRegistry.svelte';
import ViewSettings from './ViewSettings.svelte';
import ViewVuln from './ViewVuln.svelte';
import ViewRepo from './ViewRepo.svelte';
import { page, type Route } from '../../router.ts';
import { readInterfaces, readInbox, catalogWithFacts, offeringPage, goldenPathPage, myServices, goalOf, readMap, readBuildPage, readCreatePage, readRegistryPage, readSettingsPage, readVulnPage, readRepoPage } from '../../data/flows/reads.ts';
import { soft } from '../../data/core.ts';

const build = (b?: string) => (r: Route) => r.seg[0] === 'build' && (b === undefined || r.seg[1] === b);
export const SETTINGS_TABS = ['people', 'agents', 'connections', 'safety', 'advanced'];
const top = (a: string) => (r: Route) => r.seg[0] === a;
const cat = () => soft(catalogWithFacts());
// the page of one offering or golden path: build/<page>/<name>
const one = (b: string) => (r: Route) => build(b)(r) && !!r.seg[2];
const nm = (r: Route) => r.seg[2] ?? '';
// W3 P3 (#706 4.2): one level below an offering, its own screen: build/offer/<name>/<interface|adapter|producer>
const level = (l: string) => (r: Route) => one('offer')(r) && r.seg[3] === l && (l === 'adapter' ? r.seg.length <= 5 : r.seg.length === 4);
const offerLoad = async (r: Route) => ({ page: await offeringPage(nm(r)), name: nm(r) });

export const pages = [
  page({ match: (r) => build('new')(r) && !!goalOf(r.query), view: CfView, load: readCreatePage }),
  page({ match: build('registry'), view: ViewRegistry, load: readRegistryPage }),
  page({ match: build('service'), view: ServiceBuilder, load: async (r) => ({ svc: nm(r) }) }),
  page({ match: build('path'), view: BuildPath, load: async () => { const [map, c, inbox] = await Promise.all([readMap(), cat(), soft(readInbox({}))]); return { map, cat: c, ladder: inbox?.ladder ?? null }; } }),
  page({ match: level('interface'), view: LevelInterface, load: offerLoad }),
  page({ match: level('adapter'), view: LevelAdapter, load: offerLoad }),
  page({ match: level('producer'), view: LevelProducer, load: offerLoad }),
  page({ match: (r) => one('offer')(r) && r.seg.length === 3, view: BuildOfferPage, load: async (r) => { const [p, map, mine] = await Promise.all([offeringPage(nm(r)), readMap(), myServices()]); return { page: p, map, mine, name: nm(r) }; } }),
  page({ match: one('golden-paths'), view: BuildGoldenPage, load: async (r) => { const [gp, map] = await Promise.all([goldenPathPage(nm(r)), readMap()]); return { gp, map, name: nm(r) }; } }),
  page({ match: build('catalog'), view: BuildCatalog, load: async () => { const [c, ifaces] = await Promise.all([cat(), readInterfaces()]); return { cat: c, ifaces }; } }),
  page({ match: build('advanced'), view: BuildAdvanced, load: readBuildPage }),
  page({ match: build(), view: ViewBuild, load: readBuildPage }),
  // R4-17 (RC52): a Settings tab the address names that Settings has not is the one NotFound, never the first tab silently
  page({ match: top('settings'), view: ViewSettings, load: readSettingsPage, missing: (_, r) => (r.seg[1] && !SETTINGS_TABS.includes(r.seg[1]) ? { kind: 'Settings tab', name: r.seg[1], back: ['Settings', '#/settings'] } : null) }),
  page({ match: top('vulnerabilities'), view: ViewVuln, load: readVulnPage }),
  page({ match: top('repositories'), view: ViewRepo, load: readRepoPage }),
];
