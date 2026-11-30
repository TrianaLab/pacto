<script lang="ts">
  // The mockup's updBar (#600, phase M3): updates that arrived while the reader was touching a live region wait here.
  // Apply lands them now (the page re-reads in place); Later hides the bar until the next change.
  import { live, applyUpdates, later } from '../lib/live.svelte.ts';
  import { asOfText, plural } from './kit/kit.ts';

  const n = $derived(live.later ? 0 : live.pending);
  function apply() {
    const keep = document.activeElement;
    applyUpdates();
    // the update may replace what had focus: focus goes to the page, never to nowhere
    queueMicrotask(() => { if (keep && !document.contains(keep)) document.querySelector<HTMLElement>('#main')?.focus(); });
  }
</script>

<div id="upd-bar" class="upd-bar" hidden={!n} role="status">{#if n}<span>{plural(n, 'update')} waiting where you are reading · as of {asOfText(live.asOf)}</span><button type="button" class="btn sm" id="upd-apply" onclick={apply}>Apply</button><button type="button" class="btn sm" id="upd-later" onclick={later}>Later</button>{/if}</div>
