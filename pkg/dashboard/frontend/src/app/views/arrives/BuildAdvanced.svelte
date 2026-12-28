<script lang="ts">
  // #/build/advanced (#600 M16 phase 9): every block on one list, each row opening its kind's editor; the platform map as
  // declarations to edit as code, checked as you type through POST /api/block/plan; and the same work for an agent.
  // Typed code is the draft's own text until the next form edit, and the unsaved changes bar publishes it.
  import { fieldResult } from '../../kit/fieldCheck.svelte.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { untrack } from 'svelte';
  import { figAttrs } from '../../data/figures.ts';
  import PagedList from '../../kit/PagedList.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import HlYaml from './HlYaml.svelte';
  import MapReview from './MapReview.svelte';
  import { fcSize } from './arrives.ts';
  import { createBlockFlow } from '../../data/blockFlow.svelte.ts';
  import { plural, withQ, pathOf } from '../../kit/kit.ts';
  import { promptOf } from '../../kit/prompts.ts';
  import { gateName } from '../../kit/vocab.ts';
  import { mapYaml, ladderChange, cfAcceptHref, cfGoalHref, edLoad, edGraph, edCode, edSaveCode, type EdDraft, type PlatformMap } from '../../data/builder/reads.ts';
  import type { Catalog } from '../../data/builder/reads.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  import { readPending } from '../../data/builder/drafts.ts';
  import { waitingOfferings } from '../../data/builder/catalog.ts';
  import { foundSaid } from '../../data/flows/found.ts';
  import { hrefFor, type Route } from '../../router.ts';
  import { ladderCode } from '../delivery/delivery.ts';
  import { toYaml } from '../../data/flows/yaml.ts';

  let { route, map = null, cat = null, ints = null }: { route: Route; map?: PlatformMap; cat?: Catalog | null; ints?: { name: string; usedFor: string[] }[] | null } = $props();
  let d = $state<EdDraft>({ envs: [], ladders: [] });
  $effect.pre(() => { if (map) d = edLoad(map); });
  const M = $derived(map ? edGraph(map, d) : null);

  // every block with its kind and what it gives; a row opens where that kind is edited
  type Blk = { n: string; gt: string; gives: string; h: string; found?: boolean };
  const golden = $derived(cat?.golden ?? []);
  // R9-09 (RC03): a found offering already proposed reads as waiting (the one drafts read), never offered again
  let waits = $state(new Map<string, string>());
  void readPending().then((l) => (waits = waitingOfferings(l)));
  // the platform map's ladders and environments: the served facts (pkg/facts ladders, platform.environments)
  const FL = $derived(fact('ladders', homeScope()));
  const FE = $derived(fact('platform.environments', {}));
  const blocks = $derived<Blk[]>(map ? [
    { n: 'Path to production', gt: 'Environments and ladders', gives: FL.state !== 'known' ? `${factSaid(FL)} ladders over ${factSaid(FE)}` : FL.total ? `${factSaid(FL)} over ${factSaid(FE)}` : 'a path with no ladder yet', h: '#/build/path' }, // R6-40: the rows below name each environment; this row names each ladder once, never every ladder's steps again
    ...map.rungs.map((r) => ({ n: r.name, gt: 'Environments and ladders', gives: 'an environment', h: '#/build/path?' + new URLSearchParams({ focus: 'env:' + r.id }) })),
    { n: 'Temporary environments', gt: 'Environments and ladders', gives: 'per pull request environments that expire on their own', h: '#/build/path?focus=env:temporary' },
    ...(cat?.offerings ?? []).map((o) => (o.prov === 'inferred' && waits.has(o.n) ? { n: o.n, gt: 'Offerings', gives: foundSaid(o, waits), h: hrefFor(`/build/offer/${encodeURIComponent(o.n)}`) } : o.prov === 'inferred' ? { n: o.n, gt: 'Offerings', gives: foundSaid(o), h: cfAcceptHref('offer', o.n), found: true } : { n: o.n, gt: 'Offerings', gives: o.src || `published by ${o.pub || 'your platform team'}`, h: '#/offerings/' + encodeURIComponent(o.n) })),
    ...golden.map((g) => ({ n: g.n, gt: 'Golden paths', gives: g.prov === 'inferred' ? `found in ${g.pub || 'a catalog'}` : 'a template new services start from', h: g.prov === 'inferred' && g.acceptable ? cfAcceptHref('golden-path', g.n) : '#/golden-paths/' + encodeURIComponent(g.n), found: g.prov === 'inferred' })),
    { n: 'Interfaces and adapters', gt: 'Interfaces and adapters', gives: 'what services ask for and how this platform builds it', h: '#/build/catalog?open=adapters' },
    { n: 'Producers', gt: 'Producers', gives: 'the packages that create the resources behind offerings', h: '#/sources?focus=src:crossplane' },
    { n: 'Imported catalogs', gt: 'Catalogs', gives: "other installations' signed catalogs of offerings and golden paths", h: cfGoalHref('catalog') },
    ...map.gates.map((g) => ({ n: gateName(g.type), gt: 'Gates', gives: `on ${plural(g.steps, 'step')}`, h: '#/build/path?' + new URLSearchParams({ focus: 'gb:' + g.type }) })),
    { n: 'Agent access', gt: 'Agent access', gives: 'which agent identities may read or propose changes', h: '#/settings?open=set-agents' },
    ...(ints ?? []).map((x) => ({ n: x.name, gt: 'Integrations', gives: x.usedFor.join(', ') || 'detected at install', h: '#/sources' })),
  ] : []);
  let lq = $state(untrack(() => route.query.get('lq') ?? ''));
  const listed = $derived(blocks.filter((b) => !lq.trim() || `${b.n} ${b.gt} ${b.gives}`.toLowerCase().includes(lq.trim().toLowerCase())));

  // the platform map as declarations: typed text is the draft's own until the next form edit, checked a moment after a key
  let draft = $state<string | null>(edCode());
  const src = $derived(draft ?? (M ? mapYaml(M, d) : ''));
  // R15-fields: with the map unread the page says Unknown above and plans nothing, never a refusal of its own
  const flow = createBlockFlow(() => (M ? [ladderChange(M, d, src)] : []));
  let checkT: ReturnType<typeof setTimeout> | undefined;
  const spec = promptOf({ kind: 'platform', name: 'your platform', goal: 'Build the platform map with me: environments, ladders and their gates', cmd: 'pacto block plan ladder/platform-map', mcp: 'pacto_block_plan',
    steps: ['Read the environments and ladders with pacto_delivery_environments.', 'Plan the change with pacto_block_plan and fix every refusal code.', 'Preview the impact; a person publishes.'] });
</script>

<Crumb parts={[['Build', '#/build'], ['Advanced']]} />
<!-- R8-36: the page Build links as "all blocks, code" has the Code button every page has, the platform map as published -->
<PageHeader title="Advanced" code={map ? ladderCode(map) : null} ask={spec}></PageHeader>
<p class="purpose">Every block, the platform map as code, and the same work for an agent.</p>
<section class="sec" aria-labelledby="ba-l"><h2 id="ba-l" class="h4">All blocks</h2>{#if !map}<p class="more">Unknown: Pacto could not read the environments.</p>{/if}
  <label class="fld"><span>Find a block</span><input type="search" data-mlq="1" value={lq} autocomplete="off" spellcheck="false" aria-describedby="mlq-n" oninput={(e) => { lq = e.currentTarget.value; history.replaceState(null, '', withQ(pathOf(), { lq })); }}></label><p class="more" id="mlq-n" role="status">{listed.length ? 'The blocks that match are listed below' : 'Pacto finds no block that matches'}</p>
  <!-- audit r3 W31 (RC39): the list is paged (kit/PagedList) --><PagedList items={listed} key="bap" per={50} label="blocks" cls="rows">{#snippet row(b)}<li class:inf={b.found}><span class="t1"><a href={b.h}>{b.n}</a></span><span class="r more">{b.gt}</span><span class="s">{b.gives}</span></li>{/snippet}</PagedList></section>
<section class="sec" aria-labelledby="ba-c"><h2 id="ba-c" class="h4">Code</h2><p class="more">The platform map as declarations.</p>
  {#if M}<div class="cv-ed"><HlYaml text={src} /><textarea id="cv-src" {@attach fcSize} spellcheck="false" autocomplete="off" aria-label="Platform map declarations, YAML" aria-describedby="cv-errs" aria-invalid={fieldResult('src', flow.errs).invalid('src')} value={src} oninput={(e) => { draft = (e.currentTarget as HTMLTextAreaElement).value; edSaveCode(draft); fcSize(e.currentTarget as HTMLTextAreaElement); flow.reset(); clearTimeout(checkT); checkT = setTimeout(() => void flow.preview(), 600); }}></textarea></div>
    <ul id="cv-errs" class="cv-errs" aria-live="polite">{#each flow.errs as e (e.code + e.message)}<li data-code={e.code}><span class="g g-err" aria-hidden="true">✕</span> {e.message}</li>{:else}{#if flow.plan}<li class="ok"><span class="g g-ok" aria-hidden="true">✓</span> Valid</li>{:else}<li class="more">{flow.busy ? 'Checking…' : 'Not checked yet: edit the declarations to check them.'}</li>{/if}{/each}</ul>
  <!-- R10-06 (RC64): Code shows the whole planned change: the gate checks the draft sets are blocks of their own, published
       with the map in the same Review, each as the declarations it plans (a window's blocked days and hours among them) -->
  {#if M && Object.keys(d.pol ?? {}).length}<h3 class="h4">Gate checks this draft sets</h3><p class="more">Published with the platform map in the same Review.</p>{#each Object.entries(d.pol ?? {}) as [n, v] (n)}<pre class="code" data-cv-pol={n}>{toYaml({ kind: 'policy', name: n, values: v }).replace(/^\n/, '')}</pre>{/each}{/if}
  {:else}<p class="more">Pacto could not read the platform map: its declarations are unknown.</p>{/if}</section>
<p class="more bk-how">How it works: <a href="#/build/registry">where your platform lives, from GitOps to OCIOps</a></p>
<MapReview {map} draft={d} onedit={(x) => (d = x)} code={draft} />
