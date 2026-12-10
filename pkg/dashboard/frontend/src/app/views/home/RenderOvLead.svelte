<script lang="ts">
  import { W } from '../../kit/words.ts';
  // renderOvLead(): Home showing everything leads with the platform and the wins; the decisions wait in the
  // queue beside the drawing on every scope (one list). The platform blocks are the kinds Build draws, built and found.
  import WinsCard from './WinsCard.svelte';
  import CreateMenu from '../arrives/CreateMenu.svelte';
  import type { HomeExtra } from '../../data/api/home.ts';
  let { extra }: { extra: HomeExtra } = $props();
</script>

<div id="ov-lead" class="ovlead"><div class="ovgrid"><section class="card ovblocks" aria-labelledby="ovb-h"><h2 id="ovb-h">Your platform <span class="more">{extra.blocks ? `${extra.blocks.reduce((a, b) => a + b.built, 0)} blocks built` : 'blocks unknown'}</span></h2>{#if extra.blocks}<ul class="minib">{#each extra.blocks as g (g.t)}<li><a href="#/build"><b>{g.t}</b><span class="more">{g.built} built{#if g.found}{' · '}{g.found} found{/if}</span></a></li>{/each}</ul>{:else}<p class="more">Pacto reads neither the environments nor the catalog here, so your platform's blocks are unknown.</p>{/if}<div class="actions"><CreateMenu /><a href="#/welcome">See what Pacto found in your clusters</a></div></section>
    <WinsCard wins={extra.wins} id="ov" max={3} /></div></div>
