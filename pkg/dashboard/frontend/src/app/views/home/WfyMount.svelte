<script lang="ts">
  // The mockup's wfyMount(): Waiting for you, always on top of Home whatever the filter: the delivery decisions you may
  // take, three at a time, each with its Agent prompt.
  import AgentPrompt from '../../AgentPrompt.svelte';
  import { decSpec, promptOf } from '../../kit/prompts.ts';
  import type { Decision } from '../../data/api/home.ts';
  let { decisions }: { decisions: Decision[] | null } = $props();
  const it = $derived((decisions ?? []).filter((d) => d.mayDecide).slice(0, 3));
</script>

<section class="wfy card" id="wfy" aria-labelledby="wfy-h"><h2 class="h4" id="wfy-h">Waiting for you <span class="more">{it.length}</span></h2>{#if it.length}<ul class="rows">{#each it as x (x.name)}<li><span class="t1"><a href="#/delivery/decisions/{encodeURIComponent(x.name)}">{x.title}</a></span><span class="s"><AgentPrompt spec={promptOf(decSpec({ title: x.title, ev: x.why, why: x.why, act: `approve:${x.name}`, outcome: x.outcome }))} /></span></li>{/each}</ul>{:else if decisions}<p class="calm"><span class="g g-ok" aria-hidden="true">✓</span> Nothing waits for you.</p>{:else}<p class="more">Pacto reads no delivery engine here, so what waits for you is unknown.</p>{/if}</section>
