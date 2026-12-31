<script lang="ts">
  import { wordOf } from '../../data/states.ts';
  // #/interfaces/<name> and #/adapters/<name> (#600 M16 phase 9): the old address of an interface or adapter page. It is
  // edited where it is used, in How it is built on Build's page of an offering (#600 M16 phase 13b-2), so the address shows
  // a short chooser of the offerings that implement the interface or bind the adapter; one no offering uses yet is edited
  // on Build > The catalog.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import NotFound from '../../kit/NotFound.svelte';
  import { plural, detailHref } from '../../kit/kit.ts';
  import type { CanonicalPage } from '../../data/api/canonical.ts';
  import PriceSection from '../entity/PriceSection.svelte';

  let { canon, name, kind }: { canon: CanonicalPage | null; name: string; kind: 'interface' | 'adapter' } = $props();
  const offs = $derived(canon?.facts.offerings ?? []);
  // an interface one offering implements opens that offering: a search for it lands where a person can act, never on a
  // page with one link (cold test minor 3); an adapter keeps its chooser, since it is changed on Build
  $effect(() => { if (kind === 'interface' && offs.length === 1) location.replace(detailHref('off', offs[0])); });
</script>

{#if !canon}
  <NotFound kind={wordOf('entity.kind', kind)} {name} back={['The catalog', '#/build/catalog']} />
{:else}
  <Crumb parts={[['Build', '#/build'], ['The catalog', '#/build/catalog'], [canon.n]]} level={kind === 'interface' ? 3 : 4} />
  <PageHeader title={canon.n} asOf={canon.asOf} />
  <p class="purpose">{kind === 'interface' ? 'An interface is what services ask for, the same on every platform.' : `An adapter builds ${canon.facts.interface || 'an interface'} on one platform.`} Open the offering that {kind === 'interface' ? 'implements' : 'binds'} it to see how it is built.</p>
  {#if offs.length}<ul class="rows" data-choose={kind} aria-label="Offerings">{#each offs as o (o)}<li><a class="t1" href="#/build/offer/{encodeURIComponent(o)}?tab=built">{o}</a></li>{/each}</ul>
  {:else}<p class="more" data-choose-none="1">No offering {kind === 'interface' ? 'implements' : 'binds'} it yet. <a href="#/build/catalog?open=adapters">Interfaces and adapters</a> lists it with what no offering uses.</p>{/if}
  <!-- cold test W8: an adapter's price and free-tier fit, as its row serves it (CanonicalFacts.cost) -->
  {#if kind === 'adapter'}<PriceSection cost={canon.facts.cost ? { '*': canon.facts.cost } : null} what={canon.n} />{/if}
{/if}
