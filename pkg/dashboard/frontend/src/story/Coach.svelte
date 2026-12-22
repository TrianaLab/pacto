<script lang="ts">
  // The coach line: the frame's sentence, "Detected: …" once the action is seen,
  // Skip and Next. The sentence takes focus on each frame (tabindex -1).

  interface Props {
    narration: string;
    detected: string | null;
    // what the story waits for, instead of pointing at nothing: the engine getting the step ready, or the page
    waiting?: string | null;
    // the reader left the step's page: the way back to it
    ontakeback?: (() => void) | null;
    // the action of the step before, skipped without happening
    skipped?: string | null;
    canSkip: boolean;
    canNext: boolean;
    sentence?: HTMLElement | null;
    onskip: () => void;
    onnext: () => void;
  }
  let { narration, detected, waiting = null, ontakeback = null, skipped = null, canSkip, canNext, sentence = $bindable(null), onskip, onnext }: Props = $props();
</script>

<div class="sx-coach" data-testid="story-coach">
  <p class="sx-sentence" tabindex="-1" bind:this={sentence} data-testid="story-narration">{narration}</p>
  {#if skipped}<span class="sx-wait" data-testid="story-skipped">Skipped: {skipped} It did not happen.</span>{/if}
  {#if waiting && !detected}<span class="sx-wait" role="status" data-testid="story-waiting">{waiting}</span>{/if}
  {#if waiting && !detected && ontakeback}<button type="button" class="btn sm" data-testid="story-take-back" onclick={ontakeback}>Take me back</button>{/if}
  <span class="sx-side">
    {#if detected}<span class="sx-detected" data-testid="story-detected">Detected: {detected} ✓</span>{/if}
    {#if canSkip}<button type="button" class="btn sm" onclick={onskip}>Skip</button>{/if}
    {#if canNext}<button type="button" class="btn primary sm" onclick={onnext}>Next</button>{/if}
  </span>
</div>

<style>
  .sx-coach {
    display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-4);
    padding: var(--sp-3) var(--sp-4);
    background: var(--c-surface-raised); color: var(--c-text);
    border: 1px solid var(--c-border); border-radius: var(--radius-md); box-shadow: var(--shadow-md);
  }
  /* a coach squeezed beside a dialog puts its Next under the sentence, never the sentence into one word per line */
  .sx-sentence { flex: 1 1 18rem; margin: 0; font-size: var(--text-sm); }
  .sx-sentence:focus { outline: none; }
  .sx-sentence:focus-visible { outline: 2px solid var(--c-accent); outline-offset: 2px; }
  .sx-side { display: inline-flex; align-items: center; gap: var(--sp-2); flex: none; }
  .sx-wait { color: var(--c-text-3); font-size: var(--text-xs); }
  .sx-detected { color: var(--c-text-3); font-size: var(--text-xs); }
  @media (max-width: 640px) {
    .sx-coach { box-shadow: none; }
    .sx-side { display: none; }
  }
</style>
