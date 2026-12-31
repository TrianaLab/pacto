<script lang="ts">
  // envChip(): one target of an environment, its state glyph and name, linking to its cluster; when the read
  // says why it runs there (its placement), a "?" opens the reason.
  import { envMark, targetWhy, envHref } from './delivery.ts';
  import { openDialog } from '../../ui.svelte.ts';
  import { actorWord } from '../../../lib/format.ts';
  import type { Target } from '../../data/api/delivery.ts';
  let { e, rid = '', env = null, hide = false }: { e: Target; rid?: string; env?: { name: string; prov: string } | null; hide?: boolean } = $props();
  const w = $derived(targetWhy(e));
  // a target Pacto read only as a namespace names no cluster, so it opens none (a cluster page of that name is not found)
  const cl = $derived(e.group.startsWith('cluster ') ? `#/clusters/${encodeURIComponent(e.name)}` : '');
  const open = () => openDialog({ kind: 'custom', label: `Why does ${env?.name ?? rid} run on ${e.name}?`, body: why });
</script>

{#snippet why()}<h2 tabindex="-1">Why does {env?.name ?? rid} run on {e.name}?</h2><dl class="kvg"><dt>Because</dt><dd>{w?.text}</dd><dt>Decided by</dt><dd>{actorWord(w?.by ?? '')}</dd>{#if w?.confirmed}<dt>Confirmed by</dt><dd>{actorWord(w.confirmed)}</dd>{/if}<dt>Cluster labels</dt><dd class="mono">{e.labels && Object.keys(e.labels).length ? Object.entries(e.labels).map(([a, b]) => `${a}=${b}`).join(', ') : 'unknown: no GitOps or cluster manager the hub reads labels it'}</dd><dt>Running {env?.name ?? rid} since</dt><dd>unknown: Pacto reads no start time for a target</dd>{#if env}<dt>The environment</dt><dd>{env.name}, {env.prov}</dd>{/if}</dl><div class="actions">{#if cl}<a class="btn" href={cl}>Open the cluster</a>{/if}{#if w?.kind === 'namespace'}<a class="btn" href="#/delivery" data-envwhy-confirm="1">Confirm or refuse it in Delivery</a>{/if}{#if rid || env}<a class="btn" href={envHref(rid || env!.name)} data-envwhy-plc="1">Its placements</a>{/if}<button type="button" class="btn" data-dclose="1">Close</button></div>{/snippet}
<span class="envw" hidden={hide}>{#snippet chip()}{@const g = envMark(e.st)}<span class="g g-{g[0]}" aria-hidden="true">{g[1]}</span>{e.name}<span class="visually-hidden">, {e.st}</span>{/snippet}{#if cl}<a class="envc" href={cl} title="{e.name}: {e.why || e.st}{w ? ' · ' + w.text : ''}" data-envn={e.name}>{@render chip()}</a>{:else}<span class="envc" title="{e.name}: {e.why || e.st}{w ? ' · ' + w.text : ''}" data-envn={e.name}>{@render chip()}</span>{/if}{#if w}<button type="button" class="why-b" data-envwhy="{rid}|{e.name}" aria-label="Why is {e.name} here?" title="Why is this here?" onclick={open}>?</button>{/if}</span>
