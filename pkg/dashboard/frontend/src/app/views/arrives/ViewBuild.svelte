<script lang="ts">
  import { objRef } from '../../kit/acting.ts';
  import { EVERY_TEAM, homeScope } from '../../data/shell/home.ts';
  import { sameTeam } from '../../../lib/team.ts';
  import FactFig from '../../kit/FactFig.svelte';
  // #/build, the Build home: three doors into one builder (maintainer, 2026-12-17). A service (level 1: new or existing,
  // with its data, routes, certificates and agents), The platform (environments, ladders, gates, data sources and agent
  // permissions) and The catalog (levels 2 to 5: offer what you built, save a golden path, add one from a reference). Each
  // door has a live count; a Getting started checklist shows until the first publish of the platform map, and Advanced
  // lists every block and the code. Sidebar Build always opens here (cold test 3, C13). Each card ends on an Open button,
  // so it reads as something to click (cold test 11 C15).
  import { W } from '../../kit/words.ts';
  import { ownWant } from '../../kit/acting.ts';
  import Act from '../../kit/Act.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import { builderHref, NEW_SERVICE_DOOR } from './arrives.ts';
  import PendingDrafts from '../../kit/PendingDrafts.svelte';
  import MapReview from './MapReview.svelte';
  import Metrics from '../../kit/Metrics.svelte';
  import AuditSection from '../../kit/AuditSection.svelte';
  import IsoDefs from '../../iso/IsoDefs.svelte';
  import DoorArt from './DoorArt.svelte';
  import { readPending, mineOf, draftHref, draftTitle, isFiled } from '../../data/builder/drafts.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { ownerKey } from '../../kit/scope.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { latest } from '../../kit/resource.svelte.ts';
  import { plural } from '../../kit/kit.ts';
  import { BUILD_DOORS, BUILD_GOALS, BUILD_LEVELS, COMBINE, doorOf } from '../../kit/vocab.ts';
  import type { PlatformMap } from '../../data/builder/reads.ts';
  import { serviceNames, serviceWords } from '../../data/builder/reads.ts';
  import { actor } from '../../../lib/session.svelte.ts';
  import { canAct, when, PLATFORM, PLATFORM_REF } from '../../data/builder/perm.ts';
  import type { Catalog } from '../../data/builder/reads.ts';
  import type { Route } from '../../router.ts';

  let { map = null, cat = null }: { route: Route; map?: PlatformMap; cat?: Catalog | null; ints?: unknown } = $props();
  // the platform map is published once the registry holds its document
  const published = $derived(!!map?.doc);
  const unk = 'unknown';
  // Build a service counts the services there are to change, from the one selector every count of them uses (cold test 5 C6)
  let svcs = $state<Awaited<ReturnType<typeof serviceNames>> | undefined>(undefined);
  $effect(() => void serviceNames().then((x) => (svcs = x)));
  // what Pacto found running that nobody declared: the served fact (pkg/facts offerings.found)
  const FF = $derived(fact('offerings.found', {}));
  const found = $derived(FF.state === 'known' ? FF.total : null);
  const FD = $derived(fact('offerings.declared', {}));
  // the platform map's environments, ladders and gates: the served facts (pkg/facts), as Build > Advanced and the ladder list read them
  const FE = $derived(fact('platform.environments', {})), FL = $derived(fact('ladders', homeScope())), FG = $derived(fact('platform.gates', {}));
  // the steps are judged once every figure is known: one read or unknown leaves the step unknown (null), never not done
  const fig = $derived(FE.state === 'known' && FL.state === 'known' && FG.state === 'known' ? { envs: FE, ladders: FL, gates: FG } : null);
  const steps = $derived<[string, boolean | null, string][]>([
    ['Environments', fig ? fig.envs.total > 0 : null, '#/build/path?focus=new:env'],
    ['Ladder', fig ? fig.ladders.total > 0 : null, '#/build/path?new=ladder'],
    ['Gates', fig ? fig.gates.total > 0 : null, '#/build/path'],
    ['Offerings', cat ? cat.offTotal > 0 : null, '#/build/catalog'],
    ['Publish', map ? published : null, '#/build/path'],
  ]);
  // each door's live count: unknown when its read failed, never a guessed zero
  const counts = $derived<Record<string, string>>({
    service: serviceWords(fact('services.declared', EVERY_TEAM), actor().teams.length ? fact('services.declared', { team: actor().teams.map(ownerKey).join(',') }) : null),
    platform: fig ? `${factSaid(fig.envs)} · ${factSaid(fig.ladders)}` : `environments ${unk}`,
    catalog: cat ? `${factSaid(FD)} declared · ${plural(cat.gpTotal, 'golden path')}${found ? ` · ${found} not offered yet` : ''}` : `offerings ${unk}`,
  });
  // maintainer feedback 11: three quick starts per door, each the one start of its goal (BUILD_GOALS), so no goal is
  // reached two ways; the builder opens already pointed at the task
  const G = (k: string) => BUILD_GOALS[k][1];
  const QUICK: Record<string, [t: string, h: string, ex?: string][]> = {
    // R7-18 (RC25): every quick start builds something at its door's level; letting an agent act is The platform's agent
    // permissions, never a service start
    // R9-13 (RC25): New service has one door here, the header's, under its one label (the sidebar's): no second start
    service: [['Add a database to a service', builderHref({ find: 'database' }, 'build')], ['Add a cache to a service', builderHref({ find: 'cache' }, 'build')]],
    platform: [[W.newEnvironment, G('environment')], ['Put a gate before prod', G('gate')], ['Connect a data source', G('source')]],
    catalog: [['Offer something to teams', G('offer')], [COMBINE.t, G('combine'), COMBINE.ex], ['Save a template as a golden path', G('golden-path')], ['Import an adapter', G('adapter')]],
  };
  // Continue where you left off: the person's own open drafts, newest first, at most three, each with its door and level
  const DOOR_OF: Record<string, [door: string, level: number | null]> = { service: ['service', 1], offering: ['catalog', 2], 'golden-path': ['catalog', 2], interface: ['catalog', 3], adapter: ['catalog', 4], producer: ['catalog', 5] };
  const where = (kind: string) => { const [d, lv] = DOOR_OF[kind] ?? ['platform', null]; return `${BUILD_DOORS.find((x) => x.id === d)?.t ?? d}${lv ? `, level ${lv}` : ''}`; };
  const drafts = latest(() => readPending(), () => 'build-drafts');
  const mineD = $derived(mineOf(drafts.value ?? null, actor().name));
  // round 3 W10 (RC33): one Audit section on Build, about the platform map, your team's services and the declared offerings
  const teamSvcs = $derived(svcs ? Object.entries(svcs.owners).filter(([, o]) => actor().teams.some((t) => sameTeam(t, o))).map(([n]) => n) : []);
  let hidden = $state((() => { try { return localStorage.getItem('pacto-build-start') === 'hide'; } catch { return false; } })());
  const hide = () => { hidden = true; try { localStorage.setItem('pacto-build-start', 'hide'); } catch { /* storage off: hidden for this page */ } };
</script>

<!-- cold test 16 C15: New service first; how Build is organised (its levels) one click away, never the lead -->
{#snippet primary()}<Act action={ownWant('create', 'a new service')} class="btn primary" href={doorOf('service').h} data-bk-new="service">{NEW_SERVICE_DOOR}</Act>{/snippet}
<PageHeader title="Build" {primary} />
<p class="purpose">Start a new service or open a builder below. Nothing changes until you publish.</p>
<!-- one permission sentence (flow audit C1), said after the page's purpose and before any edit: what a person outside team platform changes here is a request -->
{#if !actor().agent && when(canAct(PLATFORM_REF, 'blockPublish'), { loading: false, allowed: false, refused: true })}<p class="more" data-build-asks>Team platform reviews what you change in offerings and golden paths. You build and publish your team's services yourself.</p>{/if}
<details class="more bk-howorg" data-bk-howorg><summary class="linkb">How Build is organised</summary><p data-bk-levels-intro>Building is choosing how deep to go. You start at a service and what it uses; each step down, Open the next level on any block (or H), changes how what it uses is made, down to {BUILD_LEVELS.at(-1)![1]}. Stop at the highest step that does what you need.</p></details>
<PendingDrafts build />
<svg class="bk-defs" width="0" height="0" aria-hidden="true" focusable="false"><IsoDefs /></svg>
{#if mineD.length}<section class="bk-cont" aria-labelledby="bk-cont-h"><h2 class="h4" id="bk-cont-h">Continue where you left off</h2>
  <!-- R10-07 (RC46): a draft of yours that waits is never offered only Continue: Withdraw removes it, from the one permission result -->
  <ul class="rows">{#each mineD as d (d.id)}<li data-bk-cont={d.id}><a class="t1" href={draftHref(d)}>{draftTitle(d)}</a><span class="more">{where(d.kind)}</span>{#if !isFiled(d)}<span class="r"><Act action={{ act: `draft-withdraw:${d.id}`, ref: objRef(d.kind, d.name ?? ''), by: d.author }} class="btn sm">Withdraw</Act></span>{/if}</li>{/each}</ul></section>{/if}
<ul class="bk-jobs" aria-label="What do you want to build?">
  {#each BUILD_DOORS as d (d.id)}<li class="bk-door"><a class="card bk-job" href={d.h} data-bk-door={d.id}><DoorArt door={d.id} /><b>{d.t}</b>{#if d.id === 'platform' && !published}<span class="tag acc">Start here</span>{/if}<span class="more">{d.says}</span>{#if d.lv}<ul class="more bk-lvs" data-bk-lv={d.id}>{#each BUILD_LEVELS.slice(d.lv[0] - 1, d.lv[1]) as [n, ch] (n)}<li><b>The {n}:</b> {ch}</li>{/each}</ul>{/if}<span class="bk-n" data-bk-count={d.id}>{#if d.id === 'platform' && fig}<span {...figAttrs('platform.environments')} data-fig-value={fig.envs.state === 'known' ? fig.envs.total : undefined}><FactFig f={fig.envs} /></span> · <span {...figAttrs('ladders')} data-fig-value={fig.ladders.total}><FactFig f={fig.ladders} /></span> · <span {...figAttrs('platform.gates')} data-fig-value={fig.gates.total}><FactFig f={fig.gates} /></span>{:else}{counts[d.id]}{/if}</span><span class="btn sm bk-go" data-bk-go={d.id}>Open</span></a>
    <ul class="bk-qs" aria-label="Quick starts: {d.t}" data-bk-qs={d.id}>{#each QUICK[d.id] ?? [] as [t, h, ex] (t)}<li><a href={h}>{t}</a>{#if ex}<span class="more" data-bk-qs-ex>{ex}</span>{/if}</li>{/each}</ul></li>{/each}
  {#if !published && !hidden}<li class="card bk-start" aria-labelledby="bk-st-h"><h2 class="h4" id="bk-st-h">Getting started <button type="button" class="linkb more" data-bk-hide="1" onclick={hide}>hide</button></h2>
    <ol class="bk-steps">{#each steps as [t, ok, h] (t)}<li data-bk-step={t} data-done={ok ? '1' : undefined}><span class="g {ok ? 'g-ok' : 'g-wait'}" aria-hidden="true">{ok ? '✓' : ok === null ? '?' : '○'}</span> <a href={h}>{t}</a>{#if ok === null}<span class="more"> unknown</span>{/if}</li>{/each}</ol><p class="more">Shown until the first publish.</p></li>{/if}
</ul>
<p class="more bk-adv"><a href="#/build/advanced" data-bk-adv="1">Advanced: all blocks, code</a> · <a href="#/build/registry?share=1" data-bk-share="1">Share a catalog</a></p>
<!-- the page's quiet Metrics and Audit log (flow audit C11, M11): what the platform's gates did to changes, and the events
     about what Build publishes, each one step from its full list -->
<Metrics label="the platform" />
<!-- read once the team's services are known: a read of the offerings alone would be superseded and its total never shown -->
<AuditSection read={svcs !== undefined} objs={['platform-map', ...teamSvcs, ...(cat?.offerings ?? []).filter((o) => o.prov === 'declared').map((o) => o.n)]} ref="ladder/platform-map" label="what Build publishes" fold />
<!-- R11-07: on the hub the unsaved bar sits after the doors, in the flow of the page, never floating over the cards -->
<div class="bk-hub"><MapReview {map} /></div>
