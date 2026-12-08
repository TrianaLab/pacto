// The area module the router loads for build, welcome, settings, vulnerabilities and repositories (#600, M10): the
// mockup's router lines for each, drawing its view with what data/api/arrives.ts read for the address.
import ViewBuild from './ViewBuild.svelte';
import CfChooser from './CfChooser.svelte';
import CfView from './CfView.svelte';
import ViewRegistry from './ViewRegistry.svelte';
import BuildEnvironments from './BuildEnvironments.svelte';
import ViewWelcome from './ViewWelcome.svelte';
import ViewSettings from './ViewSettings.svelte';
import ViewVuln from './ViewVuln.svelte';
import ViewRepo from './ViewRepo.svelte';
import { page, type Route } from '../../router.ts';
import { goalOf, readBuildPage, readCreatePage, readRegistryPage, readEnvironmentsPage, readWelcomePage, readSettingsPage, readVulnPage, readRepoPage } from '../../data/api/arrives.ts';

const build = (b?: string) => (r: Route) => r.seg[0] === 'build' && (b === undefined || r.seg[1] === b);
const top = (a: string) => (r: Route) => r.seg[0] === a;

export const pages = [
  page({ match: (r) => build('new')(r) && !!goalOf(r.query), view: CfView, load: readCreatePage }),
  // an unknown goal says so above the chooser
  page({ match: build('new'), view: CfChooser, load: async (r) => ({ unknown: r.query.get('goal') || '' }) }),
  page({ match: build('registry'), view: ViewRegistry, load: readRegistryPage }),
  page({ match: build('environments'), view: BuildEnvironments, load: readEnvironmentsPage }),
  page({ match: build(), view: ViewBuild, load: readBuildPage }),
  page({ match: top('welcome'), view: ViewWelcome, load: readWelcomePage }),
  page({ match: top('settings'), view: ViewSettings, load: readSettingsPage }),
  page({ match: top('vulnerabilities'), view: ViewVuln, load: readVulnPage }),
  page({ match: top('repositories'), view: ViewRepo, load: readRepoPage }),
];
