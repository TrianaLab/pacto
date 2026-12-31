<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { human } from '../../kit/human.ts';
  import { figAttrs } from '../../data/figures.ts';
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import { fact, type FactKnown } from '../../data/facts.registry.ts';
  import { listBlocks } from '../../data/ax/reads.ts';
  // touchedBody(): how Pacto relates to each object it touches (managed, adopted, wrapped, observed), read
  // from GET /api/block/list?touched=true, one page. The search and the relation filter narrow the page in place. A read
  // that fails is unknown, never "nothing touched"; a partial page says a missing object is unknown.
  import { untrack } from 'svelte';
  import Fig from '../../kit/Fig.svelte';
  import Adopt from './Adopt.svelte';
  import type { BlockList } from '../../../lib/api.ts';
  import { fmt, plural, withQ, pathOf } from '../../kit/kit.ts';
  import type { Route } from '../../router.ts';
  import { latest } from '../../kit/resource.svelte.ts';
  import { whyText } from '../../data/errors.ts';

  let { route }: { route: Route } = $props();
  // the declared objects an adoption plans (pkg/block adoptionDocument): an observed one is adopted, an adopted one changes step or is released
  const ADOPTS = ['Application', 'Kustomization', 'HelmRelease'];
  const REL: [string, string, string][] = [['managed', 'Managed', 'Pacto created it and writes its labels'], ['adopted', 'Adopted', 'Pacto took ownership; labels written at adoption'], ['wrapped', 'Wrapped', 'rendered through a Composition; labels written when Pacto takes ownership'], ['observed', 'Observed', 'Pacto only reads it; never written']];
  const read = latest<BlockList>(() => listBlocks({ touched: true }));
  const page = $derived(read.error ? null : read.value);
  const err = $derived(read.error ? whyText(read.error) : '');
  const rel = $derived(route.query.get('rel') || '');
  let qv = $state(untrack(() => route.query.get('q') || ''));
  const O = $derived((page?.objects ?? []).map((o) => ({ rel: o.relation, kind: o.gvk.kind, name: o.name, ns: o.namespace ?? '', where: [o.namespace, o.environment].filter(Boolean).join(' · '), via: o.block || o.service || '' })));
  // each relation's tile: the served touched.byRelation over every page of the touched read (the tab and the cluster
  // cards read it too); the list below is the page this read holds, searched in place (its held figure, touched.shown)
  const NF = $derived(Object.fromEntries(REL.map(([k]) => [k, fact('touched.byRelation', { object: k })])));
  // a relation Pacto cannot tell (or still reads) is null: worded unknown, drawn at the floor width
  const n = $derived(Object.fromEntries(REL.map(([k]) => [k, NF[k].state === 'known' ? (NF[k] as FactKnown).total : null])) as Record<string, number | null>);
  const shown = $derived(O.filter((o) => (!rel || o.rel === rel) && (!qv.trim() || `${o.kind} ${o.name} ${o.where} ${o.via}`.toLowerCase().includes(qv.trim().toLowerCase()))));
</script>

{#if page === undefined}<p class="more" role="status" aria-busy="true">Pacto is reading the objects it touches…</p>
{:else if page === null}<Empty title="What Pacto touches is unknown" why="Pacto could not read it: {err}." act={{ label: 'See the data sources', href: hrefFor('/sources') }} />
{:else}
  <Fig question="How does Pacto relate to each object?" answer="Pacto writes labels only on what it manages or owns." key={false}>
    <div class="tb-bar" role="img" aria-label={REL.map(([k, l]) => `${l} ${n[k] ?? 'unknown'}`).join(', ')}>{#each REL as [k, l] (k)}<span class="tb-s r-{k}" style="flex:{Math.max(n[k] ?? 0, O.length / 60)}" title="{l}: {n[k] == null ? 'unknown' : fmt(n[k])}"></span>{/each}</div>
    <ul class="tb-tiles">{#each REL as [k, l, why] (k)}<li class="tb-t r-{k}"><button type="button" data-tbrel={k} aria-pressed={rel === k} onclick={() => (location.hash = withQ(pathOf(), { rel: rel === k ? '' : k }))}><b {...figAttrs('touched.byRelation', k)}><FactFig f={NF[k]} bare /></b> {l}<span class="more">{why}</span></button></li>{/each}</ul>
  </Fig>
  {#if page.partial}<p class="more" data-partial="1">{page.partial}: an object missing here is unknown.</p>{/if}
  <section class="sec" aria-labelledby="tb-h"><h2 class="h4" id="tb-h">Find an object</h2><label class="fld tb-q"><span>Search by kind, name, cluster or block</span><input type="search" data-tbq="1" bind:value={qv} autocomplete="off" spellcheck="false" aria-describedby="tb-n"></label><p class="more" id="tb-n" role="status">{shown.length ? 'Objects' : 'Pacto finds no object'}{qv.trim() ? ` that match "${qv.trim()}"` : ''}{rel ? `, ${rel} only` : ''}</p>
    <div id="tb-res">{#each REL.filter(([k]) => shown.some((o) => o.rel === k)) as [k, l] (k)}{@const R = shown.filter((o) => o.rel === k)}<section class="tb-g r-{k}" aria-labelledby="tbg-{k}"><h3 class="h4" id="tbg-{k}">{l} </h3><ul class="pe-chips">{#each R.slice(0, 30) as o, i (i)}<li class="pe-chip tb-o" title={o.via}><span><span>{human(o.kind)} <b>{o.name}</b></span> <span class="more">{o.where}</span></span>{#if ADOPTS.includes(o.kind) && (o.rel === 'observed' || o.rel === 'adopted')}<Adopt kind={o.kind} name={o.name} namespace={o.ns} adopted={o.rel === 'adopted'} />{/if}</li>{/each}</ul>{#if R.length > 30}<p class="more">More than these; narrow the search</p>{/if}</section>{:else}{#if O.length}<Empty title="No object matches" why="The search and the filters leave none of the objects Pacto touches." act={null} />{:else}<Empty title="Pacto touches no object yet" why="Nothing Pacto created or adopted runs in the clusters it reads." act={{ label: 'Add a cluster', href: hrefFor('/sources') }} />{/if}{/each}</div></section>
{/if}
