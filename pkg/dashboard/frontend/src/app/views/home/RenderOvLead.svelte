<script lang="ts">
  import { W } from '../../kit/words.ts';
  // renderOvLead(): Home showing everything leads with the platform and the wins; the decisions wait in the
  // queue beside the drawing on every scope (one list). The platform blocks are the kinds Build draws, built and found.
  import WinsCard from './WinsCard.svelte';
  import CreateMenu from '../arrives/CreateMenu.svelte';
  import { readBlocks, type HomeExtra, type Blocks } from '../../data/api/home.ts';
  let { extra }: { extra: HomeExtra } = $props();
  // the platform blocks are read after the page draws (they cost several reads on a large fleet); undefined while reading
  let blocks = $state<Blocks | undefined>(undefined);
  // they wait for the page's own reads (the engine answers one read at a time), then read once
  // ponytail: polls the page's busy mark every 50 ms; a page-drawn event if more views need it
  const drawn = () => new Promise<void>((r) => { const t = () => (document.getElementById('app')?.hasAttribute('aria-busy') ? setTimeout(t, 50) : r()); setTimeout(t, 50); });
  $effect(() => { let on = true; drawn().then(readBlocks).then((b) => { if (on) blocks = b; }, () => { if (on) blocks = null; }); return () => { on = false; }; });
</script>

<div id="ov-lead" class="ovlead"><div class="ovgrid"><section class="card ovblocks" aria-labelledby="ovb-h"><h2 id="ovb-h">Your platform <span class="more">{blocks ? `${blocks.reduce((a, b) => a + b.built, 0)} blocks built` : blocks === null ? 'blocks unknown' : ''}</span></h2>{#if blocks}<ul class="minib">{#each blocks as g (g.t)}<li><a href="#/build"><b>{g.t}</b><span class="more">{g.built} built{#if g.found}{' · '}{g.found} found{/if}</span></a></li>{/each}</ul>{:else if blocks === null}<p class="more">Pacto reads neither the environments nor the catalog here, so your platform's blocks are unknown.</p>{/if}<div class="actions"><CreateMenu /><a href="#/welcome">See what Pacto found in your clusters</a></div></section>
    <WinsCard wins={extra.wins} id="ov" max={3} /></div></div>
