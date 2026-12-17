<script lang="ts">
  // #/build, the Build home (#600 M16 phase 9): what do you want to do? Three job cards with live counts (Path to production,
  // Offer something to teams, Golden paths), a Getting started checklist until the first publish of the platform map, and
  // Advanced (every block, the code, an agent). Sidebar Build always opens here, before and after the first publish
  // (cold test 3, C13).
  import PageHeader from '../../PageHeader.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import CreateMenu from './CreateMenu.svelte';
  import MapReview from './MapReview.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import { plural } from '../../kit/kit.ts';
  import { actor, canChange, PLATFORM } from '../../../lib/session.svelte.ts';
  import type { PlatformMap } from '../../data/api/arrives.ts';
  import { serviceNames } from '../../data/api/entity.ts';
  import type { Catalog } from '../../data/api/offerings.ts';
  import type { Route } from '../../router.ts';

  let { map = null, cat = null }: { route: Route; map?: PlatformMap; cat?: Catalog | null; ints?: unknown } = $props();
  // the platform map is published once the registry holds its document
  const published = $derived(!!map?.doc);
  const unk = 'unknown';
  // Build a service counts the services there are to change, from the one selector every count of them uses (cold test 5 C6)
  let svcs = $state<Awaited<ReturnType<typeof serviceNames>> | undefined>(undefined);
  $effect(() => void serviceNames().then((x) => (svcs = x)));
  const found = $derived(cat ? cat.offerings.filter((o) => o.prov === 'inferred').length : null);
  const gates = $derived(map ? map.ladders.reduce((n, l) => n + Object.values(l.gates).flat().filter((g) => g.block).length, 0) : null);
  const steps = $derived<[string, boolean | null, string][]>([
    ['Environments', map ? map.rungs.length > 0 : null, '#/build/path?focus=new:env'],
    ['Ladder', map ? map.ladders.length > 0 : null, '#/build/path?new=ladder'],
    ['Gates', gates == null ? null : gates > 0, '#/build/path'],
    ['Offerings', cat ? cat.offTotal > 0 : null, '#/build/offer'],
    ['Publish', map ? published : null, '#/build/path'],
  ]);
  let hidden = $state((() => { try { return localStorage.getItem('pacto-build-start') === 'hide'; } catch { return false; } })());
  const hide = () => { hidden = true; try { localStorage.setItem('pacto-build-start', 'hide'); } catch { /* storage off: hidden for this page */ } };
</script>

<PageHeader title="Build">{#snippet actions()}{#if !actor().agent}<CreateMenu />{/if}{/snippet}</PageHeader>
<!-- one permission sentence (flow audit C1), said before any edit: what a person outside team platform changes here is a request -->
{#if !actor().agent && !canChange(PLATFORM)}<p class="more" data-build-asks>Team platform publishes the path to production, offerings and golden paths: what you change there becomes a request they review. Your team's services you build and publish yourself.</p>{/if}
<p class="purpose">Shape the platform your teams use. Edits stay drafts until you publish.</p>
<PendingDrafts build />
<ul class="bk-jobs" aria-label="What do you want to do?">
  <li><a class="card bk-job" href="#/build/path" data-bk-job="path"><b>Path to production</b>{#if !published}<span class="tag acc">Start here</span>{/if}<span class="more">Where services run, the order they move through and the gates on each step.</span><span class="bk-n" data-bk-count="path">{map ? `${plural(map.rungs.length, 'environment')} · ${plural(map.ladders.length, 'ladder')}, the orders a version moves through them` : `environments ${unk}`}</span></a></li>
  <li><a class="card bk-job" href="#/build/service" data-bk-job="service"><b>Build a service</b><span class="more">Change what one service uses and connects to on its 3D view, or start a new one.</span><span class="bk-n" data-bk-count="service">{svcs ? `${plural(svcs.more ? svcs.total : svcs.names.length, 'service')} to change` : svcs === null ? `services ${unk}` : ''}</span></a></li>
  <li><a class="card bk-job" href="#/build/offer" data-bk-job="offer"><b>Offer something to teams</b><span class="more">What teams can request, such as a database, and how it is built.</span><span class="bk-n" data-bk-count="offer">{cat ? `${plural(cat.offTotal, 'offering')} · ${found} not offered yet` : `offerings ${unk}`}</span></a></li>
  <li><a class="card bk-job" href="#/build/golden-paths" data-bk-job="golden"><b>Golden paths</b><span class="more">Templates new services start from.</span><span class="bk-n" data-bk-count="golden">{cat ? plural(cat.gpTotal, 'golden path') : `golden paths ${unk}`}</span></a></li>
  {#if !published && !hidden}<li class="card bk-start" aria-labelledby="bk-st-h"><h2 class="h4" id="bk-st-h">Getting started <button type="button" class="linkb more" data-bk-hide="1" onclick={hide}>hide</button></h2>
    <ol class="bk-steps">{#each steps as [t, ok, h] (t)}<li data-bk-step={t} data-done={ok ? '1' : undefined}><span class="g {ok ? 'g-ok' : 'g-wait'}" aria-hidden="true">{ok ? '✓' : ok === null ? '?' : '○'}</span> <a href={h}>{t}</a>{#if ok === null}<span class="more"> unknown</span>{/if}</li>{/each}</ol><p class="more">Shown until the first publish.</p></li>{/if}
</ul>
<p class="more bk-adv"><a href="#/build/advanced" data-bk-adv="1">Advanced: all blocks, code</a> · <a href="#/build/registry?share=1" data-bk-share="1">Share a catalog</a></p>
<!-- the page's quiet Metrics and Audit log (flow audit C11, M11): what the platform's gates did to changes, and the events
     about what Build publishes, each one step from its full list -->
<Metrics label="the platform" />
<AuditSection read objs={['platform-map', ...(cat?.offerings ?? []).filter((o) => o.prov === 'declared').map((o) => o.n)]} ref="ladder/platform-map" label="what Build publishes" fold />
<MapReview {map} />
