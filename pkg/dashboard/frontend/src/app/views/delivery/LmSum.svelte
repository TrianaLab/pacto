<script lang="ts">
  // The mockup's lmSum(): the map's answer in one line, how many changes move, wait at a gate or are held, and how many
  // need you. A change the host could not list (past the read's bound) still counts in the moving total.
  import type { DlvModel } from '../../data/api/delivery.ts';
  let { M }: { M: DlvModel } = $props();
  const c = (s: string) => M.toks.filter((t) => t.st === s).length;
  const moving = $derived(Math.max(M.movingTotal, M.toks.length) - c('waiting') - c('held'));
</script>

<span><span class="g g-run" aria-hidden="true">→</span>{moving} moving</span><span><span class="g g-wait" aria-hidden="true">⧗</span>{c('waiting')} at a gate</span><span><span class="g g-warn" aria-hidden="true">▲</span>{c('held')} held</span>{#if M.needs.length}<a href="#/delivery" data-jump="nu-h"><b>{M.needs.length} need you</b></a>{:else}<span><span class="g g-ok" aria-hidden="true">✓</span>nothing needs you</span>{/if}
