<script lang="ts" generics="T">
  // Res (flow audit B3): the five states of one read (kit/resource.svelte.ts), drawn the same on every page.
  //   loading  "Reading <waits>…", so a skeleton always says what it waits for; never a claim
  //   error    one plain sentence (data/errors.ts whyText: no code, no asset address) and Try again
  //   empty    the page's own empty state (a string is drawn with kit/Empty); only once the read answered
  //   partial  the answer, then one line saying some sources did not answer, so a missing row reads as unknown
  //   ready    the answer
  import type { Snippet } from 'svelte';
  import Empty from './Empty.svelte';
  import { whyText } from '../data/errors.ts';
  import type { ResState } from './resource.svelte.ts';
  type R = { readonly state: ResState; readonly value: T | undefined; readonly error: unknown; retry?: () => void };
  let { r, waits, empty, children }: { r: R; waits: string; empty?: string | Snippet; children: Snippet<[T]> } = $props();
</script>

{#if r.state === 'loading'}<p class="more" role="status" aria-busy="true" data-res="loading"><span class="spin" aria-hidden="true">◌</span> Reading {waits}…</p>
{:else if r.state === 'error'}<p class="callout err" role="alert" data-res="error">{whyText(r.error)}{#if r.retry}{' '}<button type="button" class="btn sm" onclick={() => r.retry?.()}>Try again</button>{/if}</p>
{:else if r.state === 'empty'}{#if typeof empty === 'string'}<Empty title={empty} data-res="empty" />{:else if empty}{@render empty()}{/if}
{:else}{@render children(r.value as T)}{#if r.state === 'partial'}<p class="more" data-res="partial">Some data sources did not answer, so this may be incomplete.</p>{/if}{/if}
