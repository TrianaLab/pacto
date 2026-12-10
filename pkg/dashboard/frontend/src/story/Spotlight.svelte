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
    class="sx-spot"
    aria-hidden="true"
    data-testid="story-spotlight"
    style:top="{rect.top - PAD}px"
    style:left="{rect.left - PAD}px"
    style:width="{rect.width + PAD * 2}px"
    style:height="{rect.height + PAD * 2}px"
    style:transition={reduced ? 'none' : 'top 240ms ease-out, left 240ms ease-out, width 240ms ease-out, height 240ms ease-out'}
  ></div>
{/if}

<style>
  .sx-spot {
    position: fixed; z-index: var(--z-sticky); pointer-events: none;
    border: 2px solid var(--c-accent); border-radius: var(--radius-md);
    box-shadow: var(--shadow-md);
  }
</style>
