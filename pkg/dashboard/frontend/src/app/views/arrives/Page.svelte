<script lang="ts">
  // The area's page (#600, M10): the mockup's router lines for build, welcome, settings, vulnerabilities and
  // repositories, each drawing its view with what data/api/arrives.ts read for the address.
  import ViewBuild from './ViewBuild.svelte';
  import CfChooser from './CfChooser.svelte';
  import CfView from './CfView.svelte';
  import ViewRegistry from './ViewRegistry.svelte';
  import BuildEnvironments from './BuildEnvironments.svelte';
  import ViewWelcome from './ViewWelcome.svelte';
  import ViewSettings from './ViewSettings.svelte';
  import ViewVuln from './ViewVuln.svelte';
  import ViewRepo from './ViewRepo.svelte';
  import { goalOf, stepOf } from '../../data/api/arrives.ts';
  import type { Route } from '../../router.ts';

  let { route, ...data }: { route: Route } & Record<string, any> = $props();
  const [a, b] = $derived(route.seg);
  const goal = $derived(goalOf(route.query));
</script>

{#if a === 'build' && b === 'new'}
  {#if goal}<CfView {goal} step={stepOf(route.query)} use={route.query.get('use') || ''} cat={data.cat} releases={data.releases} teams={data.teams} map={data.map} clusters={data.clusters} registry={data.registry} where={data.where} />{:else}<CfChooser unknown={route.query.get('goal') || ''} />{/if}
{:else if a === 'build' && b === 'registry'}<ViewRegistry registry={data.registry} repos={data.repos} cur={data.cur} events={data.events} ver={data.ver} refs={data.refs} runs={data.runs} cat={data.cat} catalogs={data.catalogs} />
{:else if a === 'build' && b === 'environments'}<BuildEnvironments {route} map={data.map} ladder={data.ladder} />
{:else if a === 'build'}<ViewBuild {route} map={data.map} cat={data.cat} ints={data.ints} />
{:else if a === 'welcome'}<ViewWelcome found={data.found} breaks={data.breaks} cat={data.cat} adopt={data.adopt} />
{:else if a === 'settings'}<ViewSettings {route} inst={data.inst} audit={data.audit} clusters={data.clusters} gates={data.gates} decl={data.decl} grants={data.grants} />
{:else if a === 'vulnerabilities'}<ViewVuln id={b ?? ''} adv={data.adv ?? null} gates={data.gates ?? null} aud={data.aud ?? null} />
{:else if a === 'repositories'}<ViewRepo path={route.seg.slice(1).join('/')} repo={data.repo} />
{/if}
