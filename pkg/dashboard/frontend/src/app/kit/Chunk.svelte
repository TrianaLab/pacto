<script lang="ts" generics="M">
  // Chunk (R7-25, RC60): the one way a part loads its code chunk (a dialog, the palette, the drill, the not-found page).
  // It is a read like any other: loading draws `pending` (or nothing: a dialog opens when it lands), a failed load is the
  // one LoadError with its real cause and Try again (kit/chunkLoad.ts pageFailure: a redeployed chunk reloads once), and
  // only a landed chunk renders. With no pending, a hidden busy marker says the part is on its way (a crawl or a test
  // waiting on aria-busy never lists the page before the part lands). A raw {#await import()} drew nothing at all when the file did not arrive.
  import type { Snippet } from 'svelte';
  import LoadError from './LoadError.svelte';
  import { pageFailure } from './chunkLoad.ts';
  import type { Failure } from '../data/errors.ts';
  // quiet: a part of a page that already says it failed (the trail and title above "This page could not load"): its own
  // failure is that one, so it draws nothing rather than a second notice (R17-14: a "taking longer" banner above a red
  // "could not load")
  let { load, pending, children, quiet = false }: { load: () => Promise<M>; pending?: Snippet; children: Snippet<[M]>; quiet?: boolean } = $props();
  let mod = $state<M | undefined>(undefined);
  let failed = $state<Failure | null>(null);
  let n = $state(0);
  $effect(() => {
    void n;
    let live = true;
    load().then((m) => { if (live) { mod = m; failed = null; } }, async (e) => { const f = await pageFailure(e); if (live && f) failed = f; });
    return () => { live = false; };
  });
</script>

{#if mod !== undefined}{@render children(mod)}{:else if failed && !quiet}<LoadError f={failed} retry={() => { failed = null; n++; }} data-chunk-error="" />{:else if pending}{@render pending()}{:else}<span hidden aria-busy="true" data-chunk-loading></span>{/if}
