<script lang="ts">
  // #/interfaces/<name> and #/adapters/<name> (#600 M16 phase 9): the old address of an interface or adapter page. It is
  // edited where it is used, in an offering's How it is built, so the address shows a short chooser of the offerings that
  // implement the interface or bind the adapter; one no offering uses yet is edited on Build > Offer something.
  import Crumb from '../../kit/Crumb.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import NotFound from '../../kit/NotFound.svelte';
  import { plural, detailHref } from '../../kit/kit.ts';
  import type { CanonicalPage } from '../../data/api/canonical.ts';

  let { canon, name, kind }: { canon: CanonicalPage | null; name: string; kind: 'interface' | 'adapter' } = $props();
  const offs = $derived(canon?.facts.offerings ?? []);
</script>

{#if !canon}
  <NotFound kind={kind === 'interface' ? 'Interface' : 'Adapter'} {name} back={['Offerings', '#/offerings']} />
{:else}
  <Crumb parts={[['Offerings', '#/offerings'], [canon.n]]} />
  <PageHeader title={canon.n} asOf={canon.asOf} />
  <p class="purpose">{kind === 'interface' ? 'An interface is what services ask for, the same on every platform.' : `An adapter builds ${canon.facts.interface || 'an interface'} on one platform.`} Open the offering that {kind === 'interface' ? 'implements' : 'binds'} it to see how it is built.</p>
  {#if offs.length}<ul class="rows" data-choose={kind} aria-label={plural(offs.length, 'offering')}>{#each offs as o (o)}<li><a class="t1" href="{detailHref('off', o)}?tab=built">{o}</a></li>{/each}</ul>
  {:else}<p class="more" data-choose-none="1">No offering {kind === 'interface' ? 'implements' : 'binds'} it yet. <a href="#/build/offer#unused">Offer something</a> lists it with what no offering uses.</p>{/if}
{/if}
