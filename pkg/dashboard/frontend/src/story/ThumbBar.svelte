<script lang="ts">
  // The phone controls (storyboard phone frames): Skip and Next in thumb reach, 44 px
  // targets. A swipe left is Next and a swipe right is Back, through pointer events.

  interface Props {
    // The frame's one action, named (frame 7: "Approve as alice@acme.io"). It is Skip
    // under its own name: the same real click, so the bar never shows both.
    action?: string | null;
    canSkip: boolean;
    canNext: boolean;
    onskip: () => void;
    onnext: () => void;
    onback: () => void;
  }
  let { action = null, canSkip, canNext, onskip, onnext, onback }: Props = $props();

  const SWIPE_PX = 60;
  let from: { x: number; y: number } | null = null;
  function down(e: PointerEvent) {
    from = e.pointerType === 'mouse' ? null : { x: e.clientX, y: e.clientY };
  }
  function up(e: PointerEvent) {
    if (!from) return;
    const dx = e.clientX - from.x;
    const dy = e.clientY - from.y;
    from = null;
    // A mostly vertical move is a scroll, never a swipe.
    if (Math.abs(dx) < SWIPE_PX || Math.abs(dy) * 2 > Math.abs(dx)) return;
    if (dx < 0 && canNext) onnext();
    else if (dx > 0) onback();
  }
</script>

<svelte:window onpointerdown={down} onpointerup={up} onpointercancel={() => (from = null)} />

<div class="sx-thumb" data-testid="story-thumb">
  {#if canSkip && action}<button type="button" class="btn primary sx-grow" onclick={onskip}>{action}</button>
  {:else if canSkip}<button type="button" class="btn" onclick={onskip}>Skip</button>{/if}
  {#if canNext}<button type="button" class="btn primary sx-grow" onclick={onnext}>Next</button>{/if}
</div>

<style>
  .sx-thumb { display: none; gap: var(--sp-3); padding: var(--sp-3) var(--sp-4); background: var(--c-surface); border-top: 1px solid var(--c-border); }
  .sx-thumb :global(.btn) { min-height: 44px; min-width: 44px; }
  .sx-thumb :global(.sx-grow) { flex: 1; }
  @media (max-width: 640px) {
    .sx-thumb { display: flex; }
  }
</style>
