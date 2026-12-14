<script lang="ts">
  // #/build, the Build home (#600 M16 phase 9): what do you want to do? Three job cards with live counts (Path to production,
  // Offer something to teams, Golden paths), a Getting started checklist until the first publish of the platform map, and
  // Advanced (every block, the code, an agent). Until that first publish Build opens here; afterwards it opens on Path to
  // production, and the crumb back to Build (?home=1) still lands here.
  import PageHeader from '../../PageHeader.svelte';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import CreateMenu from './CreateMenu.svelte';
  import MapReview from './MapReview.svelte';
  import { plural } from '../../kit/kit.ts';
  import type { PlatformMap } from '../../data/api/arrives.ts';
  import type { Catalog } from '../../data/api/offerings.ts';
  import type { Route } from '../../router.ts';

  let { route, map = null, cat = null }: { route: Route; map?: PlatformMap; cat?: Catalog | null; ints?: unknown } = $props();
  // the platform map is published once the registry holds its document
  const published = $derived(!!map?.doc);
  $effect(() => { if (published && !route.query.get('home')) location.replace('#/build/path'); });
  const unk = 'unknown';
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

<PageHeader title="Build">{#snippet actions()}<CreateMenu />{/snippet}</PageHeader>
<p class="purpose">Shape the platform your teams use. Edits stay drafts until you publish.</p>
<PendingDrafts build />
<ul class="bk-jobs" aria-label="What do you want to do?">
  <li><a class="card bk-job" href="#/build/path" data-bk-job="path"><b>Path to production</b>{#if !published}<span class="tag acc">Start here</span>{/if}<span class="more">Where services run, the order they move through and the gates on each step.</span><span class="bk-n" data-bk-count="path">{map ? `${plural(map.rungs.length, 'environment')} · ${plural(map.ladders.length, 'ladder')}` : `environments ${unk}`}</span></a></li>
  <li><a class="card bk-job" href="#/build/service" data-bk-job="service"><b>Build a service</b><span class="more">Change what one service uses and connects to on its 3D view, or start a new one.</span><span class="bk-n" data-bk-count="service">{map ? plural(map.rungs.length, 'environment') : `environments ${unk}`}</span></a></li>
  <li><a class="card bk-job" href="#/build/offer" data-bk-job="offer"><b>Offer something to teams</b><span class="more">What teams can request, such as a database, and how it is built.</span><span class="bk-n" data-bk-count="offer">{cat ? `${plural(cat.offTotal, 'offering')} · ${found} not offered yet` : `offerings ${unk}`}</span></a></li>
  <li><a class="card bk-job" href="#/build/golden-paths" data-bk-job="golden"><b>Golden paths</b><span class="more">Templates new services start from.</span><span class="bk-n" data-bk-count="golden">{cat ? plural(cat.gpTotal, 'golden path') : `golden paths ${unk}`}</span></a></li>
  {#if !published && !hidden}<li class="card bk-start" aria-labelledby="bk-st-h"><h2 class="h4" id="bk-st-h">Getting started <button type="button" class="linkb more" data-bk-hide="1" onclick={hide}>hide</button></h2>
    <ol class="bk-steps">{#each steps as [t, ok, h] (t)}<li data-bk-step={t} data-done={ok ? '1' : undefined}><span class="g {ok ? 'g-ok' : 'g-wait'}" aria-hidden="true">{ok ? '✓' : ok === null ? '?' : '○'}</span> <a href={h}>{t}</a>{#if ok === null}<span class="more"> unknown</span>{/if}</li>{/each}</ol><p class="more">Shown until the first publish.</p></li>{/if}
</ul>
<p class="more bk-adv"><a href="#/build/advanced" data-bk-adv="1">Advanced: all blocks, code</a></p>
<MapReview {map} />
