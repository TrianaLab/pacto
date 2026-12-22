<script lang="ts">
  // #/build, the Build home: three doors into one builder (maintainer, 2026-12-17). A service (level 1: new or existing,
  // with its data, routes, certificates and agents), The platform (environments, ladders, gates, data sources and agent
  // permissions) and The catalog (levels 2 to 5: offer what you built, save a golden path, add one from a reference). Each
  // door has a live count; a Getting started checklist shows until the first publish of the platform map, and Advanced
  // lists every block and the code. Sidebar Build always opens here (cold test 3, C13). Each card ends on an Open button,
  // so it reads as something to click (cold test 11 C15).
  import PageHeader from '../../PageHeader.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import MapReview from './MapReview.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import Timeline from '../../kit/Timeline.svelte';
  import IsoDefs from '../../iso/IsoDefs.svelte';
  import DoorArt from './DoorArt.svelte';
  import { readDrafts, draftHref, draftTitle } from '../../data/api/drafts.ts';
  import { readAuditAbout } from '../../data/api/audit.ts';
  import { latest } from '../../kit/resource.svelte.ts';
  import { plural } from '../../kit/kit.ts';
  import { BUILD_DOORS, BUILD_GOALS, BUILD_LEVELS, COMBINE, doorOf } from '../../kit/vocab.ts';
  import type { PlatformMap } from '../../data/api/arrives.ts';
  import { serviceNames, serviceWords } from '../../data/api/entity.ts';
  import { actor, canChange, PLATFORM } from '../../../lib/session.svelte.ts';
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
    ['Offerings', cat ? cat.offTotal > 0 : null, '#/build/catalog'],
    ['Publish', map ? published : null, '#/build/path'],
  ]);
  // each door's live count: unknown when its read failed, never a guessed zero
  const counts = $derived<Record<string, string>>({
    service: svcs ? serviceWords(svcs, actor().teams) : svcs === null ? `services ${unk}` : '',
    platform: map ? `${plural(map.rungs.length, 'environment')} · ${plural(map.ladders.length, 'ladder')}` : `environments ${unk}`,
    catalog: cat ? `${plural(cat.offTotal, 'offering')} declared · ${plural(cat.gpTotal, 'golden path')}${found ? ` · ${found} not offered yet` : ''}` : `offerings ${unk}`,
  });
  // maintainer feedback 11: three quick starts per door, each the one start of its goal (BUILD_GOALS), so no goal is
  // reached two ways; the builder opens already pointed at the task
  const G = (k: string) => BUILD_GOALS[k][1];
  const QUICK: Record<string, [t: string, h: string, ex?: string][]> = {
    service: [['Start a new service', G('service')], ['Add a database to a service', '#/build/service?find=database'], ['Let an agent act', G('agent')]],
    platform: [['Add an environment', G('environment')], ['Put a gate before prod', G('gate')], ['Connect a data source', G('source')]],
    catalog: [['Offer something to teams', G('offer')], [COMBINE.t, G('combine'), COMBINE.ex], ['Import an adapter', G('adapter')]],
  };
  // Continue where you left off: the person's own open drafts, newest first, at most three, each with its door and level
  const DOOR_OF: Record<string, [door: string, level: number | null]> = { service: ['service', 1], offering: ['catalog', 2], 'golden-path': ['catalog', 2], interface: ['catalog', 3], adapter: ['catalog', 4], producer: ['catalog', 5] };
  const where = (kind: string) => { const [d, lv] = DOOR_OF[kind] ?? ['platform', null]; return `${BUILD_DOORS.find((x) => x.id === d)?.t ?? d}${lv ? `, level ${lv}` : ''}`; };
  const drafts = latest(() => readDrafts(), () => 'build-drafts');
  const mineD = $derived((drafts.value?.drafts ?? []).filter((d) => !!actor().name && d.author?.toLowerCase() === actor().name.toLowerCase()).slice(0, 3));
  // Recently in your team: the newest events about the platform map and your team's services, omitted when there are none
  const teamSvcs = $derived(svcs ? Object.entries(svcs.owners).filter(([, o]) => actor().teams.includes(o.replace(/^team-/, ''))).map(([n]) => n) : []);
  const recent = latest(() => (svcs ? readAuditAbout(['platform-map', ...teamSvcs]).catch(() => null) : null), () => teamSvcs.join(','));
  const recentE = $derived((recent.value?.events ?? []).slice(0, 3));
  // the heading states how many events there are (stress: a paged read states its true total), the three newest listed
  const recentN = $derived(recent.value?.total ?? recentE.length);
  let hidden = $state((() => { try { return localStorage.getItem('pacto-build-start') === 'hide'; } catch { return false; } })());
  const hide = () => { hidden = true; try { localStorage.setItem('pacto-build-start', 'hide'); } catch { /* storage off: hidden for this page */ } };
</script>

<!-- cold test 16 C15: New service first; how Build is organised (its levels) one click away, never the lead -->
{#snippet primary()}<a class="btn primary" href={doorOf('service').h} data-bk-new="service">New service</a>{/snippet}
<PageHeader title="Build" {primary} />
<p class="purpose">Start a new service or open a builder below. Nothing changes until you publish.</p>
<!-- one permission sentence (flow audit C1), said after the page's purpose and before any edit: what a person outside team platform changes here is a request -->
{#if !actor().agent && !canChange(PLATFORM)}<p class="more" data-build-asks>Team platform reviews what you change in offerings and golden paths. You build and publish your team's services yourself.</p>{/if}
<details class="more bk-howorg" data-bk-howorg><summary class="linkb">How Build is organised</summary><p data-bk-levels-intro>Building is choosing how deep to go, in {BUILD_LEVELS.length} levels. Level 1 is a service and what it uses; each level below changes how what it uses is made, down to {BUILD_LEVELS.at(-1)![1]} at level {BUILD_LEVELS.length}. Stop at the highest level that does what you need.</p></details>
<PendingDrafts build />
<svg class="bk-defs" width="0" height="0" aria-hidden="true" focusable="false"><IsoDefs /></svg>
{#if mineD.length}<section class="bk-cont" aria-labelledby="bk-cont-h"><h2 class="h4" id="bk-cont-h">Continue where you left off</h2>
  <ul class="rows">{#each mineD as d (d.id)}<li data-bk-cont={d.id}><a class="t1" href={draftHref(d)}>{draftTitle(d)}</a><span class="more">{where(d.kind)}</span></li>{/each}</ul></section>{/if}
<ul class="bk-jobs" aria-label="What do you want to build?">
  {#each BUILD_DOORS as d (d.id)}<li class="bk-door"><a class="card bk-job" href={d.h} data-bk-door={d.id}><DoorArt door={d.id} /><b>{d.t}</b>{#if d.id === 'platform' && !published}<span class="tag acc">Start here</span>{/if}<span class="more">{d.says}</span>{#if d.lv}<ul class="more bk-lvs" data-bk-lv={d.id}>{#each BUILD_LEVELS.slice(d.lv[0] - 1, d.lv[1]) as [n, ch], i (n)}<li><b>Level {d.lv[0] + i}, {n}:</b> {ch}</li>{/each}</ul>{/if}<span class="bk-n" data-bk-count={d.id}>{counts[d.id]}</span><span class="btn sm bk-go" data-bk-go={d.id}>Open</span></a>
    <ul class="bk-qs" aria-label="Quick starts: {d.t}" data-bk-qs={d.id}>{#each QUICK[d.id] ?? [] as [t, h, ex] (t)}<li><a href={h}>{t}</a>{#if ex}<span class="more" data-bk-qs-ex>{ex}</span>{/if}</li>{/each}</ul></li>{/each}
  {#if !published && !hidden}<li class="card bk-start" aria-labelledby="bk-st-h"><h2 class="h4" id="bk-st-h">Getting started <button type="button" class="linkb more" data-bk-hide="1" onclick={hide}>hide</button></h2>
    <ol class="bk-steps">{#each steps as [t, ok, h] (t)}<li data-bk-step={t} data-done={ok ? '1' : undefined}><span class="g {ok ? 'g-ok' : 'g-wait'}" aria-hidden="true">{ok ? '✓' : ok === null ? '?' : '○'}</span> <a href={h}>{t}</a>{#if ok === null}<span class="more"> unknown</span>{/if}</li>{/each}</ol><p class="more">Shown until the first publish.</p></li>{/if}
</ul>
<p class="more bk-adv"><a href="#/build/advanced" data-bk-adv="1">Advanced: all blocks, code</a> · <a href="#/build/registry?share=1" data-bk-share="1">Share a catalog</a></p>
<!-- the page's quiet Metrics and Audit log (flow audit C11, M11): what the platform's gates did to changes, and the events
     about what Build publishes, each one step from its full list -->
{#if recentE.length}<section class="bk-recent" aria-labelledby="bk-rec-h"><h2 class="h4" id="bk-rec-h">Recently in your team <span class="more">{plural(recentN, 'event')}{recentN > recentE.length ? `, newest ${recentE.length}` : ''}</span> <a class="more" href="#/audit">Audit log</a></h2><Timeline events={recentE} mini label="Recently in your team" /></section>{/if}
<Metrics label="the platform" />
<AuditSection read objs={['platform-map', ...(cat?.offerings ?? []).filter((o) => o.prov === 'declared').map((o) => o.n)]} ref="ladder/platform-map" label="what Build publishes" fold />
<MapReview {map} />
