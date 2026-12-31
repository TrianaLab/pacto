<script lang="ts">
  // cold test 16 C2: the one change summary of a promotion (delivery.ts summaryOfHeld), drawn the same on Home, the decision
  // page and its confirm step: what it creates or removes where it lands, every version in between that ships with it and
  // the waiting decision it replaced. Nothing is drawn while it is read or when Pacto cannot read it.
  import type { Move } from '../data/attention.svelte.ts';
  // head: a list drawn as its own section under this heading, only once there is something to say
  let { at, head = '' }: { at: Move; head?: string } = $props();
  let lines = $state<string[]>([]);
  $effect(() => { const m = at; let on = true; void import('../data/api/delivery.ts').then((d) => d.summaryOfHeld(m)).then((l) => { if (on) lines = l; }, () => {}); return () => { on = false; }; });
</script>

{#if lines.length}{#if head}<section class="sec" aria-label={head} data-dec-sum><h2 class="h4">{head}</h2><ul class="rows" data-change-sum={lines.length}>{#each lines as l, i (i)}<li><span class="t1">{l}</span></li>{/each}</ul></section>{:else}<span class="mq-why" data-change-sum={lines.length}>{lines.join('. ')}.</span>{/if}{/if}
