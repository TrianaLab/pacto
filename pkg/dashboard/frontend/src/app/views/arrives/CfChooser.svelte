<script lang="ts">
  // The mockup's cfChooser(): Create, one goal per kind of block, each walking four short steps.
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import { CF_GOALS, cfHref } from '../../data/api/arrives.ts';
  let { unknown = '' }: { unknown?: string } = $props();
</script>

<Crumb parts={[['Your platform', '#/build'], ['Create']]} /><PageHeader title="Create" />{#if unknown}<p class="callout warn" role="status">Pacto has nothing called "{unknown}" to create. Pick a goal instead.</p>{/if}<p class="more">What do you want to do? Each goal walks you through four short steps.</p><ul class="cf-goals">{#each CF_GOALS as [k, l, w] (k)}<li><a class="cf-goal" href={k === 'source' ? '#/sources/connect?step=1' : cfHref(k, 1)}><b>{l}</b><span class="more">{w}</span></a></li>{/each}</ul><p class="more"><a href="#/settings">Change settings</a> · how this installation behaves</p>
