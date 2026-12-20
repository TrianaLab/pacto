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
  import { plural } from '../../kit/kit.ts';
  import { BUILD_DOORS, BUILD_LEVELS } from '../../kit/vocab.ts';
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
  let hidden = $state((() => { try { return localStorage.getItem('pacto-build-start') === 'hide'; } catch { return false; } })());
  const hide = () => { hidden = true; try { localStorage.setItem('pacto-build-start', 'hide'); } catch { /* storage off: hidden for this page */ } };
</script>

<PageHeader title="Build" />
<p class="purpose">Each door opens one builder. Edits stay drafts until you publish.</p>
<!-- one permission sentence (flow audit C1), said after the page's purpose and before any edit: what a person outside team platform changes here is a request -->
{#if !actor().agent && !canChange(PLATFORM)}<p class="more" data-build-asks>Team platform reviews what you change in offerings and golden paths. You build and publish your team's services yourself.</p>{/if}
<!-- cold test 14 M16: what a level is, said once on first view, before any card names one -->
<p class="more" data-bk-levels-intro>Building is choosing how deep to go, in {BUILD_LEVELS.length} levels. Level 1 is a service and what it uses; each level below changes how what it uses is made, down to {BUILD_LEVELS.at(-1)![0]}. Stop at the highest level that does what you need.</p>
<PendingDrafts build />
<ul class="bk-jobs" aria-label="What do you want to build?">
  {#each BUILD_DOORS as d (d.id)}<li><a class="card bk-job" href={d.h} data-bk-door={d.id}><b>{d.t}</b>{#if d.id === 'platform' && !published}<span class="tag acc">Start here</span>{/if}<span class="more">{d.says}</span>{#if d.lv}<ul class="more bk-lvs" data-bk-lv={d.id}>{#each BUILD_LEVELS.slice(d.lv[0] - 1, d.lv[1]) as [n, ch], i (n)}<li><b>Level {d.lv[0] + i}, {n}:</b> {ch}</li>{/each}</ul>{/if}<span class="bk-n" data-bk-count={d.id}>{counts[d.id]}</span><span class="btn sm bk-go" data-bk-go={d.id}>Open</span></a></li>{/each}
  {#if !published && !hidden}<li class="card bk-start" aria-labelledby="bk-st-h"><h2 class="h4" id="bk-st-h">Getting started <button type="button" class="linkb more" data-bk-hide="1" onclick={hide}>hide</button></h2>
    <ol class="bk-steps">{#each steps as [t, ok, h] (t)}<li data-bk-step={t} data-done={ok ? '1' : undefined}><span class="g {ok ? 'g-ok' : 'g-wait'}" aria-hidden="true">{ok ? '✓' : ok === null ? '?' : '○'}</span> <a href={h}>{t}</a>{#if ok === null}<span class="more"> unknown</span>{/if}</li>{/each}</ol><p class="more">Shown until the first publish.</p></li>{/if}
</ul>
<p class="more bk-adv"><a href="#/build/advanced" data-bk-adv="1">Advanced: all blocks, code</a> · <a href="#/build/registry?share=1" data-bk-share="1">Share a catalog</a></p>
<!-- the page's quiet Metrics and Audit log (flow audit C11, M11): what the platform's gates did to changes, and the events
     about what Build publishes, each one step from its full list -->
<Metrics label="the platform" />
<AuditSection read objs={['platform-map', ...(cat?.offerings ?? []).filter((o) => o.prov === 'declared').map((o) => o.n)]} ref="ladder/platform-map" label="what Build publishes" fold />
<MapReview {map} />
