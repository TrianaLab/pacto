<script lang="ts">
  // Below the service scene (#452 composable blocks): who sends here through a use, where each runs and the tenant its
  // allow entry maps it to (fleet sendsHere), and each ask for access waiting on this service: a person's draft that adds
  // an allow entry. Allow publishes that draft through the pending drafts' own publish (draft-publish:, the review dialog
  // and the fresh sign-in every publish asks for). Eight are listed; Show all pages the rest, never counted here.
  import { live } from '../../../lib/live.svelte.ts';
  import { cached } from '../../data/core.ts';
  import { readDrafts, keyLabel, accessAsks, domainLabels, type Ask } from '../../data/flows/reads.ts';
  import Act from '../../kit/Act.svelte';
  import { objRef } from '../../kit/acting.ts';
  import type { SendsHere } from '../../data/api/entity.ts';
  import { detailHref } from '../../kit/kit.ts';
  import PagedList from '../../kit/PagedList.svelte';
  let { svc, sends = [] }: { svc: string; sends?: SendsHere[] } = $props();
  const SHOWN = 8;
  let all = $state(false);
  const where = (s: SendsHere) => [s.cluster && `cluster ${s.cluster}`, s.tenant && `tenant ${s.tenant}`].filter(Boolean).join(', ');
  let asks = $state<Ask[]>([]);
  $effect(() => { void live.tick; const n = svc, ss = sends; let on = true; asks = [];
    void cached('drafts:pending', readDrafts).then((l) => accessAsks(n, ss, l?.drafts ?? [])).then((a) => { if (on) asks = a; }, () => {}); return () => { on = false; }; });
  const nameOf = (key: string) => decodeURIComponent(key.split('/').pop() ?? key);
  // each service drawn as an allow entry names it (<business domain>/<name>): the first eight, read once
  let named = $state<Record<string, string>>({});
  $effect(() => { const ks = sends.slice(0, SHOWN).map((s) => s.service); let on = true; void domainLabels(ks).then((l) => { if (on) named = l; }, () => {}); return () => { on = false; }; });
  const label = (key: string) => named[key] ?? keyLabel(key);
</script>

{#if sends.length || asks.length}<section class="sec sends-here" aria-labelledby={sends.length ? 's-sends-h' : 's-asks-h'} data-sends-here>
  {#snippet one(s: SendsHere)}<li data-sends={label(s.service)}><a class="t1" href={detailHref('svc', nameOf(s.service))}><bdi>{label(s.service)}</bdi></a>{#if where(s)}<span class="s">{` (${where(s)})`}</span>{/if}</li>{/snippet}
  {#if sends.length}<h2 class="h4" id="s-sends-h">Sends here</h2>
    {#if all}<PagedList items={sends} key="sends" label="services that send to {svc}" cls="rows sends-list">{#snippet row(s)}{@render one(s)}{/snippet}</PagedList>
    {:else}<ul class="rows sends-list">{#each sends.slice(0, SHOWN) as s (s.service + s.via)}{@render one(s)}{/each}</ul>
      {#if sends.length > SHOWN}<button type="button" class="linkb" data-sends-more onclick={() => (all = true)}>Show all</button>{/if}{/if}{/if}
  {#if asks.length}<h2 class="h4" id="s-asks-h">Asks for access</h2><ul class="rows asks-list">{#each asks.slice(0, SHOWN) as a (a.id + a.entry)}<li data-ask={a.entry}><span class="t1"><bdi>{a.entry}</bdi></span><span class="r"><Act action={{ act: `draft-publish:${a.id}`, ref: objRef('service', svc), off: a.notPublishable ?? '' }} class="btn sm primary" whyId="ask-why-{a.id}">Allow</Act></span></li>{/each}</ul>
    {#if asks.length > SHOWN}<p class="more">The rest wait under Pending drafts.</p>{/if}{/if}
</section>{/if}
