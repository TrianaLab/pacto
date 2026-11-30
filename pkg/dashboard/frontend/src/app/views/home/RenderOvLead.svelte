<script lang="ts">
  // The mockup's renderOvLead(): Home showing everything leads with the platform and what needs a decision. The platform
  // blocks arrive with the platform builder (510-S10); the decisions are delivery's, each with its action and prompt.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import WinsCard from './WinsCard.svelte';
  import { decSpec, promptOf } from '../../kit/prompts.ts';
  import type { HomeExtra } from '../../data/api/home.ts';
  let { extra }: { extra: HomeExtra } = $props();
  const decs = $derived((extra.inflight?.decisions ?? []).filter((d) => d.mayDecide));
</script>

<div id="ov-lead" class="ovlead"><div class="ovgrid"><section class="card ovblocks" aria-labelledby="ovb-h"><h2 id="ovb-h">Your platform <span class="more">blocks built</span></h2><p class="more">The platform blocks arrive with the platform builder (510-S10).</p><div class="actions"><a href="#/welcome">See what Pacto found in your clusters</a></div></section>
    <section class="card ovdec" aria-labelledby="ovd-h"><h2 id="ovd-h">Needs a decision <span class="more">{decs.length}</span></h2>{#if decs.length}<ul class="rows">{#each decs.slice(0, 3) as it (it.name)}<li class="ovd-i"><a class="t1" href="#/delivery/decisions/{encodeURIComponent(it.name)}" title={it.why}>{it.title}</a><span class="ovd-a"><button type="button" class="btn sm primary" data-act="approve:{it.name}">{it.outcome.split(':')[0]}</button><AgentPrompt spec={promptOf(decSpec({ title: it.title, ev: it.why, why: it.why, act: `approve:${it.name}`, outcome: it.outcome }))} /></span></li>{/each}</ul>{:else if extra.inflight}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing waits for a decision. <a href="#/delivery/history">See past decisions</a></p>{:else}<p class="more">Pacto reads no delivery engine here, so the decisions are unknown.</p>{/if}</section>
    <WinsCard wins={extra.wins} id="ov" max={3} /></div></div>
