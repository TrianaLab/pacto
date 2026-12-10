<script lang="ts">
  // The coach line: the frame's sentence, "Detected: …" once the action is seen,
  // Skip and Next. The sentence takes focus on each frame (tabindex -1).

  interface Props {
    narration: string;
    detected: string | null;
    canSkip: boolean;
    canNext: boolean;
    sentence?: HTMLElement | null;
    onskip: () => void;
    onnext: () => void;
  }
  let { narration, detected, canSkip, canNext, sentence = $bindable(null), onskip, onnext }: Props = $props();
</script>

<div class="sx-coach" data-testid="story-coach">
  <p class="sx-sentence" tabindex="-1" bind:this={sentence} data-testid="story-narration">{narration}</p>
  <span class="sx-side">
    {#if detected}<span class="sx-detected" data-testid="story-detected">Detected: {detected} ✓</span>{/if}
    {#if canSkip}<button type="button" class="btn sm" onclick={onskip}>Skip</button>{/if}
    {#if canNext}<button type="button" class="btn primary sm" onclick={onnext}>Next</button>{/if}
  </span>
</div>

<style>
  .sx-coach {
    display: flex; align-items: center; gap: var(--sp-4);
    padding: var(--sp-3) var(--sp-4);
    background: var(--c-surface-raised); color: var(--c-text);
    border: 1px solid var(--c-border); border-radius: var(--radius-md); box-shadow: var(--shadow-md);
  }
  .sx-sentence { flex: 1; margin: 0; font-size: var(--text-sm); }
  .sx-sentence:focus { outline: none; }
  .sx-sentence:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .sx-side { display: inline-flex; align-items: center; gap: var(--sp-2); flex: none; }
  .sx-detected { color: var(--c-text-3); font-size: var(--text-xs); }
  @media (max-width: 640px) {
    .sx-coach { box-shadow: none; }
    .sx-side { display: none; }
  }
</style>
