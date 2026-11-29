<script lang="ts">
  // The coach line: the frame's sentence, "Detected: …" once the action is seen,
  // Skip and Next. The sentence takes focus on each frame (tabindex -1).
  import Button from '../lib/primitives/Button.svelte';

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

<div class="coach" data-testid="story-coach">
  <p class="sentence" tabindex="-1" bind:this={sentence} data-testid="story-narration">{narration}</p>
  <span class="side">
    {#if detected}<span class="detected" data-testid="story-detected">Detected: {detected} ✓</span>{/if}
    {#if canSkip}<Button size="sm" onclick={onskip}>Skip</Button>{/if}
    {#if canNext}<Button size="sm" variant="primary" onclick={onnext}>Next</Button>{/if}
  </span>
</div>

<style>
  .coach {
    display: flex; align-items: center; gap: var(--sp-4);
    padding: var(--sp-3) var(--sp-4);
    background: var(--c-surface-raised); color: var(--c-text);
    border: 1px solid var(--c-border); border-radius: var(--radius-md); box-shadow: var(--shadow-md);
  }
  .sentence { flex: 1; margin: 0; font-size: var(--text-sm); }
  .sentence:focus { outline: none; }
  .sentence:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .side { display: inline-flex; align-items: center; gap: var(--sp-2); flex: none; }
  .detected { color: var(--c-text-3); font-size: var(--text-xs); }
  @media (max-width: 640px) {
    .coach { border-radius: 0; box-shadow: none; }
    .side { display: none; }
  }
</style>
