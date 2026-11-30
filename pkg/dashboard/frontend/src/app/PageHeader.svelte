<script lang="ts">
  // The mockup's page header for every route (ph() as renderView and pageHeader() leave it): the title, an optional count,
  // the as-of time, the page's actions with the Code button when the page has declarations, then the purpose line.
  import type { Snippet } from 'svelte';
  import { openDialog, type CodeSpec } from './ui.svelte.ts';
  type Props = { title: string; n?: string | number; asOf?: string; purpose?: string; code?: CodeSpec | null; actions?: Snippet };
  let { title, n, asOf, purpose, code = null, actions }: Props = $props();
  const asOfText = $derived(asOf ? new Date(asOf).toLocaleString('en-US', { month: 'short', day: 'numeric', year: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false }) : '');
</script>

<div class="ph"><h1>{title}</h1>{#if n != null && n !== ''}<span class="n">{n}</span>{/if}<span class="asof">{#if asOfText}{' '}<span class="asoflbl">as of <span class="asof-t">{asOfText}</span></span>{/if}</span>{#if actions || code}<span class="ph-actions">{@render actions?.()}{#if code}<button type="button" class="btn code-btn" data-code="1" aria-haspopup="dialog" onclick={() => openDialog({ kind: 'code', code })}><span aria-hidden="true">{'{ }'}</span> Code</button>{/if}</span>{/if}</div>{#if purpose}<p class="purpose">{purpose}</p>{/if}
