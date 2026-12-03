<script lang="ts">
  // The mockup's page header for every route (ph() as renderView and pageHeader() leave it): the title, an optional count,
  // the as-of time, the page's actions with the Code button when the page has declarations, then the purpose line.
  import type { Snippet } from 'svelte';
  import { openDialog, type CodeSpec } from './ui.svelte.ts';
  import { asOfText } from './kit/kit.ts';
  import { live } from '../lib/live.svelte.ts';
  type Props = { title: string; n?: string | number; asOf?: string; purpose?: string; code?: CodeSpec | null; actions?: Snippet; tail?: Snippet };
  let { title, n, asOf, purpose, code = null, actions, tail }: Props = $props();
  // tail ends the header row: the Showing filter of Delivery and Metrics, as the mockup's showMount appends it to .ph
  // a page without its own asOf shows the fleet snapshot's, as the mockup's renderView adds it to every page header
  const asOfShown = $derived(asOfText(asOf ?? live.asOf));
</script>

<div class="ph"><h1>{title}</h1>{#if n != null && n !== ''}<span class="n">{n}</span>{/if}<span class="asof">{#if asOfShown}{' '}<span class="asoflbl">as of <span class="asof-t">{asOfShown}</span></span>{/if}</span>{#if actions || code}<span class="ph-actions">{@render actions?.()}{#if code}<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code })}><span aria-hidden="true">{'{ }'}</span> Code</button>{/if}</span>{/if}{@render tail?.()}</div>{#if purpose}<p class="purpose">{purpose}</p>{/if}
