<script lang="ts">
  // An outline around the frame's control, then around its result. It takes no
  // pointer events and dims nothing, so the dashboard under it stays usable.
  interface Props {
    rect: { top: number; left: number; width: number; height: number } | null;
    reduced: boolean;
  }
  let { rect, reduced }: Props = $props();
  const PAD = 6;
</script>

{#if rect}
  <div
    class="spot"
    aria-hidden="true"
    data-testid="story-spotlight"
    style:top="{rect.top - PAD}px"
    style:left="{rect.left - PAD}px"
    style:width="{rect.width + PAD * 2}px"
    style:height="{rect.height + PAD * 2}px"
    style:transition={reduced ? 'none' : 'top var(--dur-2) var(--ease-in-place), left var(--dur-2) var(--ease-in-place), width var(--dur-2) var(--ease-in-place), height var(--dur-2) var(--ease-in-place)'}
  ></div>
{/if}

<style>
  .spot {
    position: fixed; z-index: var(--z-sticky); pointer-events: none;
    border: 2px solid var(--c-accent); border-radius: var(--radius-md);
    box-shadow: var(--shadow-md);
  }
</style>
