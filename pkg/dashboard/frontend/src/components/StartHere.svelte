<script lang="ts">
  // Start here (#600 P37a, amendment 2026-11-24h): one dismissible first-visit strip of
  // three steps instead of explaining every control. "Got it" hides it for good in this
  // browser.
  import Button from '../lib/primitives/Button.svelte';
  import { buildUrl, fleetOverviewUrl } from '../lib/router.ts';

  const KEY = 'pacto-hint-scope';
  const seen = () => { try { return !!localStorage.getItem(KEY); } catch { return false; } };
  let hidden = $state(seen());
  function dismiss() {
    hidden = true;
    try { localStorage.setItem(KEY, '1'); } catch { /* private mode: hidden for this page */ }
  }
</script>

{#if !hidden}
  <nav class="hint" aria-label="Start here" data-testid="start-here">
    <b>Start here</b>
    <ol>
      <li><a href={fleetOverviewUrl()}>Home</a> lists what needs you and groups the fleet by domain, team or cluster</li>
      <li><a href={buildUrl()}>Build</a> is where you create offerings, golden paths, environments and gates; teams request from Offerings</li>
      <li><b>Showing</b> on Home, Delivery and Metrics filters by team; <b>Waiting for you</b> stays on top of Home</li>
    </ol>
    <Button size="sm" onclick={dismiss}>Got it</Button>
  </nav>
{/if}

<style>
  .hint {
    display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); margin: 0 0 var(--sp-4);
    padding: var(--sp-2) var(--sp-3); border: 1px solid var(--c-accent-border); border-radius: var(--radius-sm);
    background: var(--c-accent-bg); font-size: var(--text-sm); color: var(--c-text);
  }
  .hint ol { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-5); margin: 0; padding: 0 0 0 var(--sp-5); flex: 1 1 40ch; min-inline-size: 0; }
  .hint li { overflow-wrap: anywhere; }
  .hint li::marker { color: var(--c-accent); font-weight: var(--weight-semibold); }
</style>
