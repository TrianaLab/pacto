<script lang="ts">
  // The mockup's envChip(): one target of an environment, its state glyph and name, linking to its cluster; when the read
  // says why it runs there (its placement), a "?" opens the reason (the mockup's targetWhy dialog).
  import { ENV_G, targetWhy } from './delivery.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import type { Target } from '../../data/api/delivery.ts';
  let { e, rid = '', env = null }: { e: Target; rid?: string; env?: { name: string; prov: string } | null } = $props();
  const w = $derived(targetWhy(e));
  const open = () => openDialog({ kind: 'custom', label: `Why does ${env?.name ?? rid} run on ${e.name}?`, body: why });
</script>

{#snippet why()}<h2 tabindex="-1">Why does {env?.name ?? rid} run on {e.name}?</h2><dl class="kvg"><dt>Because</dt><dd>{w?.text}</dd><dt>Decided by</dt><dd>{w?.by}</dd>{#if w?.confirmed}<dt>Confirmed by</dt><dd>{w.confirmed}</dd>{/if}<dt>Cluster labels</dt><dd class="mono">{e.labels && Object.keys(e.labels).length ? Object.entries(e.labels).map(([a, b]) => `${a}=${b}`).join(', ') : 'unknown: no GitOps or cluster manager the hub reads labels it'}</dd><dt>Running {env?.name ?? rid} since</dt><dd>unknown: Pacto reads no start time for a target</dd>{#if env}<dt>The environment</dt><dd>{env.name}, {env.prov}</dd>{/if}</dl><div class="actions"><a class="btn" href="#/clusters/{encodeURIComponent(e.name)}">Open the cluster</a><a class="btn" href="#/build/environments?focus=targets">See it in Build › Environments</a><button type="button" class="btn" data-dclose="1">Close</button></div>{/snippet}
<span class="envw"><a class="envc" href="#/clusters/{encodeURIComponent(e.name)}" title="{e.name}: {e.why || e.st}{w ? ' · ' + w.text : ''}" data-envn={e.name}><span class="g g-{ENV_G[e.st][0]}" aria-hidden="true">{ENV_G[e.st][1]}</span>{e.name}<span class="visually-hidden">, {e.st}</span></a>{#if w}<button type="button" class="why-b" data-envwhy="{rid}|{e.name}" aria-label="Why is {e.name} here?" title="Why is this here?" onclick={open}>?</button>{/if}</span>
