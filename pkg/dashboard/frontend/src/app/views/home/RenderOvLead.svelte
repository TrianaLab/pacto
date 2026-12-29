<script lang="ts">
  import { lensHref } from '../../kit/scope.ts';
  import { W } from '../../kit/words.ts';
  // renderOvLead(): Home showing everything leads with the platform; the decisions wait in the
  // queue beside the drawing on every scope (one list). The platform blocks are the kinds Build draws, by name, a found one
  // chipped; how many of each is Build's (one figure, one place)
  import CreateMenu from '../arrives/CreateMenu.svelte';
  import Waiting from '../../kit/Waiting.svelte';
  import { readBlocks, type Blocks } from '../../data/shell/home.ts';
  // the platform blocks are read after the page draws (they cost several reads on a large fleet); undefined while reading
  let blocks = $state<Blocks | undefined>(undefined);
  // they wait for the page's own reads (the engine answers one read at a time), then read once
  // ponytail: polls the page's busy mark every 50 ms; a page-drawn event if more views need it
  // the poll stops when the view goes, so no timer outlives the page
  $effect(() => {
    let on = true; let id: ReturnType<typeof setTimeout> | undefined;
    new Promise<void>((r) => { const t = () => { if (!on) return; if (document.getElementById('app')?.hasAttribute('aria-busy')) id = setTimeout(t, 50); else r(); }; id = setTimeout(t, 50); })
      .then(readBlocks).then((b) => { if (on) blocks = b; }, () => { if (on) blocks = null; });
    return () => { on = false; clearTimeout(id); };
  });
</script>

<div id="ov-lead" class="ovlead"><div class="ovgrid"><section class="card ovblocks" aria-labelledby="ovb-h" aria-busy={blocks === undefined} data-after-draw><h2 id="ovb-h">Your platform <span class="more">{blocks ? 'blocks built' : blocks === null ? 'blocks unknown' : ''}</span></h2>{#if blocks}<ul class="minib">{#each blocks as g (g.t)}<li><a href="#/build"><b>{g.t}</b></a>{#if g.found}{' '}<span class="chip muted">found</span>{/if}</li>{/each}</ul>{:else if blocks === undefined}<Waiting say="Reading your platform's blocks…" />{:else if blocks === null}<p class="more">Pacto reads neither the environments nor the catalog here, so your platform's blocks are unknown.</p>{/if}<div class="actions"><CreateMenu /><a href={lensHref('inferred')} data-found-link>See what Pacto found in your clusters</a></div></section></div></div>
