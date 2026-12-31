<script lang="ts">
  // updBar (#600 phase M3, cold test 1 C8): new data that arrived while the reader was editing a field in a live region.
  // It lands by itself once they leave the field; Refresh lands it now. It sits in the top bar, so it never covers the page.
  import { live, applyUpdates } from '../lib/live.svelte.ts';

  function apply() {
    const keep = document.activeElement;
    applyUpdates();
    // the update may replace what had focus: focus goes to the page, never to nowhere
    queueMicrotask(() => { if (keep && !document.contains(keep)) document.querySelector<HTMLElement>('#main')?.focus(); });
  }
</script>

<div id="upd-bar" class="upd-bar" hidden={!live.pending} role="status">{#if live.pending}<span>New data available</span><button type="button" class="btn sm" id="upd-apply" title="Show the newest data now; it also shows by itself when you leave the field" onclick={apply}>Refresh</button>{/if}</div>
