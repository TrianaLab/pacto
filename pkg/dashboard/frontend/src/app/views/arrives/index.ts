// The area module the router loads for build, settings, vulnerabilities and repositories (#600, M10): the
// router lines for each, drawing its view with what data/api/arrives.ts read for the address. Build is its home (#/build)
// and four pages: Path to production, Offer something, Golden paths and Advanced (#600 M16 phase 9).
import ViewBuild from './ViewBuild.svelte';
import BuildPath from './BuildPath.svelte';
import BuildOffer from './BuildOffer.svelte';
import BuildGolden from './BuildGolden.svelte';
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
import { catalogWithFacts } from '../../data/api/offerings.ts';
import { goalOf, readMap, readBuildPage, readCreatePage, readRegistryPage, readSettingsPage, readVulnPage, readRepoPage } from '../../data/api/arrives.ts';

const build = (b?: string) => (r: Route) => r.seg[0] === 'build' && (b === undefined || r.seg[1] === b);
const top = (a: string) => (r: Route) => r.seg[0] === a;
const cat = () => soft(catalogWithFacts());

export const pages = [
  page({ match: (r) => build('new')(r) && !!goalOf(r.query), view: CfView, load: readCreatePage }),
  page({ match: build('registry'), view: ViewRegistry, load: readRegistryPage }),
  page({ match: build('path'), view: BuildPath, load: async () => { const [map, c, inbox] = await Promise.all([readMap(), cat(), soft(api.deliveryInbox({}))]); return { map, cat: c, ladder: inbox?.ladder ?? null }; } }),
  page({ match: build('offer'), view: BuildOffer, load: async () => { const [c, ifaces] = await Promise.all([cat(), readInterfaces()]); return { cat: c, ifaces }; } }),
  page({ match: build('golden-paths'), view: BuildGolden, load: async () => ({ cat: await cat() }) }),
  page({ match: build('advanced'), view: BuildAdvanced, load: readBuildPage }),
  page({ match: build(), view: ViewBuild, load: readBuildPage }),
  page({ match: top('settings'), view: ViewSettings, load: readSettingsPage }),
  page({ match: top('vulnerabilities'), view: ViewVuln, load: readVulnPage }),
  page({ match: top('repositories'), view: ViewRepo, load: readRepoPage }),
];
