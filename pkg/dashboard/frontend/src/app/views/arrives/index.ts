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
import SrcHub from '../ops/SrcHub.svelte';
import ViewAddCluster from '../ops/ViewAddCluster.svelte';
import ViewSource from '../ops/ViewSource.svelte';
import ViewConnect from '../ops/ViewConnect.svelte';
import { SRC_DOC, sourceOf } from '../ops/ops.ts';
import { readSources, readEvidence, readClusterInstall, readAuditAbout } from '../../data/ax/reads.ts';
import type { Component } from 'svelte';
import { SETTINGS_TAB_NAMES, PLATFORM_PARTS } from '../../kit/vocab.ts';
import { page, type Route, type Missing } from '../../router.ts';
import { readInterfaces, readInbox, catalogWithFacts, offeringPage, goldenPathPage, myServices, goalOf, readMap, readBuildPage, readCreatePage, readRegistryPage, readSettingsPage, readVulnPage, readRepoPage } from '../../data/flows/reads.ts';
import { soft } from '../../data/core.ts';

const build = (b?: string) => (r: Route) => r.seg[0] === 'build' && (b === undefined || r.seg[1] === b);
// W5 P2 (#706 D13): Settings holds the installation's own facts only; agents, safety rules and data sources are parts of
// Build > The platform (SETG[].home says where each settings group is edited)
export const SETTINGS_TABS = Object.keys(SETTINGS_TAB_NAMES);
const top = (a: string) => (r: Route) => r.seg[0] === a;
const cat = () => soft(catalogWithFacts());
// the page of one offering or golden path: build/<page>/<name>
const one = (b: string) => (r: Route) => build(b)(r) && !!r.seg[2];
const nm = (r: Route) => r.seg[2] ?? '';

// The platform plane (W5 P2, #706 D13): every platform object has one home under #/build/path/<part>[/<name>], drawn as the
// part's panel over the path-to-production scene (BuildPath with part), so the scene stays on screen. PARTS names the
// panel each part draws (areas.test.ts holds every address to it).
const pathData = async () => { const [map, c, inbox] = await Promise.all([readMap(), cat(), soft(readInbox({}))]); return { map, cat: c, ladder: inbox?.ladder ?? null }; };
const part = (p: string, sub?: (s: string | undefined) => boolean) => (r: Route) => build('path')(r) && r.seg[2] === p && (!sub || sub(r.seg[3]));
const withPart = <P extends Record<string, unknown>>(view: Component<any>, load: (r: Route) => Promise<P>) => async (r: Route) => { const [d, props] = await Promise.all([pathData(), load(r)]); return { ...d, part: { view, props } }; };
const srcHub = async () => { const [src, evidence, set] = await Promise.all([readSources(), readEvidence(), soft(readSettingsPage())]); return { src: { ...src, evidence }, set }; };
const addCluster = async () => {
  // both installs: "Or declare it with Argo CD or Flux" shows each, as the hub generates it
  const inst = (from: 'argocd' | 'flux') => readClusterInstall(from).then((t) => ({ t, err: '' }), (e: Error) => ({ t: null, err: e.message }));
  const [src, argo, flux] = await Promise.all([readSources(), inst('argocd'), inst('flux')]);
  return { src, install: { argocd: argo.t, flux: flux.t }, installErr: argo.err || flux.err };
};
// a source page: the snapshot's sources and the Audit log section about it (an unreadable log is unknown, not empty)
const oneSource = async (r: Route) => { const id = r.seg.slice(3).join('/'); const [src, aud] = await Promise.all([readSources(), readAuditAbout([id])]); return { src, id, aud }; };
const srcMissing = (p: { part?: { props: Record<string, unknown> } | null }): Missing | null => {
  const x = p.part?.props as Awaited<ReturnType<typeof oneSource>> | undefined;
  return x?.src && !sourceOf(x.src, x.id) ? { kind: 'Data source', name: x.id, back: [PLATFORM_PARTS.sources, '#/build/path/sources'] } : null;
};
const setPart = (home: string) => async () => ({ ...(await readSettingsPage()), home });
export const PARTS: Record<string, Component<any>> = { sources: SrcHub, 'sources/connect': ViewConnect, 'sources/<name>': ViewSource, clusters: SrcHub, 'clusters/add': ViewAddCluster, agents: ViewSettings, safety: ViewSettings };
const platformPages = [
  page({ match: part('sources', (s) => !s || s === 'touched' || s === 'repositories'), view: BuildPath, load: withPart(SrcHub, srcHub) }),
  // R18-10 (RC52): a kind Pacto does not connect is said through the one notice, never a silent list of every kind
  page({ match: part('sources', (s) => s === 'connect'), view: BuildPath, load: withPart(ViewConnect, async () => ({ src: await readSources() })), values: { kind: Object.keys(SRC_DOC) } }),
  // W30 (RC24): a source the snapshot does not hold is the one NotFound, decided before the page draws
  page({ match: part('sources'), view: BuildPath, load: withPart(ViewSource, oneSource), missing: srcMissing }),
  page({ match: part('clusters', (s) => s === 'add'), view: BuildPath, load: withPart(ViewAddCluster, addCluster) }),
  page({ match: part('clusters', (s) => !s), view: BuildPath, load: withPart(SrcHub, srcHub) }),
  page({ match: part('agents', (s) => !s), view: BuildPath, load: withPart(ViewSettings, setPart('platform/agents')) }),
  page({ match: part('safety', (s) => !s), view: BuildPath, load: withPart(ViewSettings, setPart('platform/safety')) }),
];

export const pages = [
  ...platformPages,
  page({ match: (r) => build('new')(r) && !!goalOf(r.query), view: CfView, load: readCreatePage }),
  page({ match: build('registry'), view: ViewRegistry, load: readRegistryPage }),
  page({ match: build('service'), view: ServiceBuilder, load: async (r) => ({ svc: nm(r) }) }),
  page({ match: (r) => build('path')(r) && !r.seg[2], view: BuildPath, load: pathData }),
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
