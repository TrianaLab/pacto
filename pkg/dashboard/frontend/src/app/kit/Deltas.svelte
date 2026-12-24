<script lang="ts">
  import { heldFigure } from '../data/facts.registry.ts';
  // deltas() (#600 M16 phase 5): what a change sets, one field per line, before and after ("size: small → large"). An
  // agent's draft opens on it. The first eight show; the rest fold, counted.
  // Cold test 14 B1: each line names its field and values in words (keyWords, valueWords), the dotted path kept in data-delta.
  // Cold test 15 M14: one span per line, so the row's flex gap never splits 'Version' from its colon.
  import { keyWords, valueWords } from '../data/deltaWords.ts';
  import type { Delta } from '../data/changeFlow.ts';
  let { d }: { d: Delta[] } = $props();
  const N = 8;
  // R7-34: a change that loosens a gate says so beside its line (pkg/block Weakens), so a reviewing person sees high →
  // critical and that it refuses fewer vulnerabilities, never a bare path
  const weakWords = (w: string) => w.replace(/^weakens the gate: /, 'Weakens the gate: ').replace(/ \([^)]*\)$/, '');
</script>

{#snippet line(x: Delta)}<li data-delta={x.key}><span><b>{keyWords(x.key)}</b>: {#if x.from}<del>{valueWords(x.from)}</del>{:else}<span class="more">not set</span>{/if} → {#if x.to}<ins>{valueWords(x.to)}</ins>{:else}<span class="more">removed</span>{/if}</span>{#if x.weakens}<strong class="weakens" data-weakens>{weakWords(x.weakens)}</strong>{/if}</li>{/snippet}
{#if d.length}<ul class="rows deltas" aria-label="What changes, before and after">{#each d.slice(0, N) as x (x.key)}{@render line(x)}{/each}</ul>{#if d.length > N}<details class="md"><summary>{heldFigure('plan.deltas', d.slice(N)).total} more fields</summary><ul class="rows deltas">{#each d.slice(N) as x (x.key)}{@render line(x)}{/each}</ul></details>{/if}{/if}
