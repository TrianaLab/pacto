<script lang="ts">
  // What renderView appends to every page header's .asof: when the answer was read. One rule for every page (r4 C12):
  // the newest of the page's own asOf and the fleet snapshot's last poll, which re-reads the page (live.tick), so a page
  // never keeps the time of its first read after a later one; no asOf, no text. Cold test 17 C2: nor is it older than the
  // newest record the page shows (live.shown)
  import { asOfText } from './kit.ts';
  import { live } from '../../lib/live.svelte.ts';
  let { asOf }: { asOf?: string } = $props();
  // cold test 16 C7 (15 M4): the browser demo runs on a fixed story clock, so its time is said to be demo data, never read
  // as today's
  const demo = !!(window as unknown as { __pactoReady?: unknown }).__pactoReady;
  const t = $derived(!asOf && !live.asOf ? '' : asOfText([asOf, live.asOf, live.shown].filter(Boolean).sort((a, b) => Date.parse(b!) - Date.parse(a!))[0]));
</script>

{#if t}{' '}<span class="asoflbl">as of <span class="asof-t">{t}</span>{#if demo}<span class="asof-demo" data-asof-demo title="The demo runs on a fixed clock: its times are the demo's, not today's">, demo data</span>{/if}</span>{/if}
