<script lang="ts">
  // The spotlight: the rest of the page dims and a clear outline, an accent line on a ring of
  // the page's own background, surrounds the frame's control, then its result. It takes no
  // pointer events, so the dashboard under it stays usable. It fades in where it lands and
  // glides when it moves from the control to the result, slowly enough to follow; with reduced
  // motion it is a still highlight. instant: the window scrolled under it, so it follows at once.
  interface Props {
    rect: { top: number; left: number; width: number; height: number } | null;
    reduced: boolean;
    instant?: boolean;
    // a dialog covers the dashboard: the spotlight goes over it, as what it points at is in the dialog
    raised?: boolean;
  }
  let { rect, reduced, instant = false, raised = false }: Props = $props();
  const PAD = 6;
</script>

{#if rect}
  <div
    class="sx-spot"
    class:still={reduced}
    class:raised
    aria-hidden="true"
    data-testid="story-spotlight"
    style:top="{rect.top - PAD}px"
    style:left="{rect.left - PAD}px"
    style:width="{rect.width + PAD * 2}px"
    style:height="{rect.height + PAD * 2}px"
    style:transition={reduced || instant ? 'none' : 'top 450ms ease-in-out, left 450ms ease-in-out, width 450ms ease-in-out, height 450ms ease-in-out'}
  ></div>
{/if}

<style>
  .sx-spot {
    position: fixed; z-index: var(--z-topbar); pointer-events: none;
    border: 3px solid var(--c-accent); border-radius: var(--radius-md);
    outline: 3px solid var(--c-bg);
    /* the dimming: a veil of the page's own background past every edge of the window, so the rest fades in both themes;
       above the page's content, under the top bar and the coach line */
    --sx-dim: 0 0 0 200vmax color-mix(in srgb, var(--c-bg) 72%, transparent);
    box-shadow: var(--sx-dim);
    animation: sx-in 450ms ease-out;
  }
  .sx-spot.still { animation: none; }
  .sx-spot.raised { z-index: var(--z-tooltip); }
  /* a phone keeps the coach line in the page, under what it points at: the outline alone, no veil over it */
  @media (max-width: 640px) { .sx-spot { box-shadow: none; } }
  @keyframes sx-in { from { opacity: 0; } }
</style>
