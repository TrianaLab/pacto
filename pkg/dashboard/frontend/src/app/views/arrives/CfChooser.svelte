<script lang="ts">
  // cfChooser(): Create, one goal per kind of block, each walking four short steps.
  import PageHeader from '../../PageHeader.svelte';
  import Crumb from '../../kit/Crumb.svelte';
  import { CF_GOALS, cfHref } from '../../data/api/arrives.ts';
  let { unknown = '' }: { unknown?: string } = $props();
  // codeFor on the chooser: what you can create, one block kind per goal
  const code = { title: 'What you can create', ref: 'pacto block list --kinds', cmd: 'pacto block list --kinds', mcp: 'pacto_block_list', files: [{ name: 'kinds.yaml', kind: 'what you can create', text: CF_GOALS.map(([, l, w, kid]) => `- goal: ${l}\n  kind: ${kid}\n  means: ${w}`).join('\n') + '\n' }] };
</script>

<Crumb parts={[['Your platform', '#/build'], ['Create']]} /><PageHeader title="Create" {code} />{#if unknown}<p class="callout warn" role="status">Pacto has nothing called "{unknown}" to create. Pick a goal instead.</p>{/if}<p class="more">What do you want to do? Each goal walks you through a few short steps and ends with Review and publish.</p><ul class="cf-goals">{#each CF_GOALS as [k, l, w] (k)}<li><a class="cf-goal" href={k === 'source' ? '#/sources/connect?step=1' : cfHref(k, 1)}><b>{l}</b><span class="more">{w}</span></a></li>{/each}</ul><p class="more"><a href="#/settings">Change settings</a> · how this installation behaves</p>
