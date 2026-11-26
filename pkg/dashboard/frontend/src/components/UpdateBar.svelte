<script>
  // UpdateBar (#600 Decision 12): the updates waiting where the reader is reading, behind
  // one sticky bar they apply when ready. It never takes focus; its polite live region
  // reads at most one summary every 30 seconds (lib/live.svelte.ts throttles it).
  import { live, applyUpdates, later } from '../lib/live.svelte.ts';
  import { formatDateTime } from '../lib/dateFormat.ts';

  const shown = $derived(live.pending > 0 && !live.later);

  // Apply and Later leave with the bar, so focus goes back to where the reader was
  // reading instead of falling to the page body.
  /** @type {HTMLElement | null} */ let bar = $state(null);
  /** @type {HTMLElement | null} */ let back = null;
  /** @param {FocusEvent} e */
  function track(e) { if (e.target instanceof HTMLElement && !bar?.contains(e.target)) back = e.target; }
  /** @param {() => void} act */
  function leave(act) {
    act();
    if (back?.isConnected) back.focus();
  }
</script>

<svelte:window onfocusin={track} />

{#if shown}
  <div class="ub" data-testid="update-bar" bind:this={bar}>
    <p class="ub-text">
      {live.pending} {live.pending === 1 ? 'update' : 'updates'} waiting where you are reading{#if live.asOf}<span class="t-meta"> · as of {formatDateTime(live.asOf)}</span>{/if}
    </p>
    <button type="button" class="btn btn-primary btn-sm" onclick={() => leave(applyUpdates)}>Apply</button>
    <button type="button" class="btn btn-sm" onclick={() => leave(later)}>Later</button>
  </div>
{/if}
<p class="visually-hidden" aria-live="polite" data-testid="live-announce">{live.announced}</p>

<style>
  .ub {
    position: sticky; inset-block-start: var(--navbar-h, 0); z-index: 20;
    display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); margin-block-end: var(--sp-3);
    padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-accent); border-radius: var(--radius-sm);
    background: var(--c-surface-raised); box-shadow: var(--shadow-md);
  }
  .ub-text { margin: 0; flex: 1 1 16rem; min-inline-size: 0; overflow-wrap: anywhere; }
  .ub .btn { min-block-size: var(--touch-min); }
  @media (pointer: coarse) { .ub .btn { min-block-size: 44px; } }
</style>
