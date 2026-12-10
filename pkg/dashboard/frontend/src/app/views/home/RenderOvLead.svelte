<script lang="ts">
  import { W } from '../../kit/words.ts';
  // renderOvLead(): Home showing everything leads with the platform and what needs a decision. The platform
  // blocks are the kinds Build draws, built and found; the decisions are delivery's, each with its action and prompt.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import WinsCard from './WinsCard.svelte';
  import CreateMenu from '../arrives/CreateMenu.svelte';
  import { decSpec, promptOf } from '../../kit/prompts.ts';
  import type { HomeExtra } from '../../data/api/home.ts';
  let { extra }: { extra: HomeExtra } = $props();
  const decs = $derived((extra.inflight?.decisions ?? []).filter((d) => d.mayDecide));
</script>

<div id="ov-lead" class="ovlead"><div class="ovgrid"><section class="card ovblocks" aria-labelledby="ovb-h"><h2 id="ovb-h">Your platform <span class="more">{extra.blocks ? `${extra.blocks.reduce((a, b) => a + b.built, 0)} blocks built` : 'blocks unknown'}</span></h2>{#if extra.blocks}<ul class="minib">{#each extra.blocks as g (g.t)}<li><a href="#/build"><b>{g.t}</b><span class="more">{g.built} built{#if g.found}{' · '}{g.found} found{/if}</span></a></li>{/each}</ul>{:else}<p class="more">Pacto reads neither the environments nor the catalog here, so your platform's blocks are unknown.</p>{/if}<div class="actions"><CreateMenu /><a href="#/welcome">See what Pacto found in your clusters</a></div></section>
    <section class="card ovdec" aria-labelledby="ovd-h"><h2 id="ovd-h">{W.needsYou} <span class="more">{decs.length}</span></h2>{#if decs.length}<ul class="rows">{#each decs.slice(0, 3) as it (it.name)}<li class="ovd-i"><a class="t1" href="#/delivery/decisions/{encodeURIComponent(it.name)}" title={it.why}>{it.title}</a><span class="ovd-a"><button type="button" class="btn sm primary" data-act={it.act}>{it.outcome.split(':')[0]}</button><AgentPrompt spec={promptOf(decSpec({ title: it.title, ev: it.why, why: it.why, act: it.act, outcome: it.outcome }))} /></span></li>{/each}</ul>{:else if extra.inflight}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing waits for a decision. <a href="#/delivery/history">See past decisions</a></p>{:else}<p class="more">Pacto reads no delivery engine here, so the decisions are unknown.</p>{/if}</section>
    <WinsCard wins={extra.wins} id="ov" max={3} /></div></div>
