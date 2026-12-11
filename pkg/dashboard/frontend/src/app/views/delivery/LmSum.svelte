<script lang="ts">
  // lmSum(): the map's answer in one line, how many changes move, wait at a gate or are held, and how many
  // need you. A change the host could not list (past the read's bound) still counts in the moving total.
  import type { DlvModel } from '../../data/api/delivery.ts';
  let { M }: { M: DlvModel } = $props();
  // the in-flight read counts every Stage the caller can read; without it, the changes on the map
  const c = (s: string) => M.toks.filter((t) => t.st === s).length;
  const moving = $derived(M.counts ? M.counts.moving : Math.max(M.movingTotal, M.toks.filter((t) => t.st !== 'held').length) - c('waiting'));
  const gate = $derived(M.counts ? M.counts.atGate : c('waiting'));
  // held: the held chips the map draws (frozen Stages and errored changes), so the line and the map always agree
  const held = $derived(c('held'));
  // "N need you" jumps to the Needs you list on this page and moves the focus to its heading
  function jump(e: MouseEvent) {
    const h = document.getElementById('nu-h');
    if (!h) return;
    e.preventDefault();
    h.setAttribute('tabindex', '-1');
    h.scrollIntoView({ block: 'start' });
    h.focus({ preventScroll: true });
  }
</script>

<span><span class="g g-run" aria-hidden="true">→</span>{moving} moving</span><span><span class="g g-wait" aria-hidden="true">⧗</span>{gate} at a gate</span><span><span class="g g-warn" aria-hidden="true">▲</span>{held} held</span>{#if M.needs.length}<a href="#/delivery" data-jump="nu-h" onclick={jump}><b>{M.needs.length} need you</b></a>{:else}<span><span class="g g-ok" aria-hidden="true">✓</span>nothing needs you</span>{/if}
