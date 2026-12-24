<script lang="ts" generics="T">
  // Res (flow audit B3): the five states of one read (kit/resource.svelte.ts), drawn the same on every page.
  //   loading  "Reading <waits>…", so a skeleton always says what it waits for; never a claim
  //   error    one plain sentence with its real cause and one action (kit/LoadError.svelte)
  //   empty    the page's own empty state (a string is drawn with kit/Empty); only once the read answered
  //   partial  the answer, then one line saying some sources did not answer, so a missing row reads as unknown
  //   ready    the answer
  import type { Snippet } from 'svelte';
  import Empty from './Empty.svelte';
  import Waiting from './Waiting.svelte';
  import { failureOf } from '../data/errors.ts';
  import LoadError from './LoadError.svelte';
  import type { ResState } from './resource.svelte.ts';
  type R = { readonly state: ResState; readonly value: T | undefined; readonly error: unknown; retry?: () => void };
  // emptyAct: what fixes an empty answer drawn from a string (kit/Empty requires it; null offers search)
  let { r, waits, empty, emptyAct = null, children }: { r: R; waits: string; empty?: string | Snippet; emptyAct?: { label: string; href?: string; onclick?: () => void } | null; children: Snippet<[T]> } = $props();
</script>

{#if r.state === 'loading'}<Waiting say="Reading {waits}…" retry={r.retry} data-res="loading" />
{:else if r.state === 'error'}<LoadError f={failureOf(r.error)} retry={r.retry} data-res="error" />
{:else if r.state === 'empty'}{#if typeof empty === 'string'}<Empty title={empty} why="Pacto read it and found none." act={emptyAct} data-res="empty" />{:else if empty}{@render empty()}{/if}
{:else}{@render children(r.value as T)}{#if r.state === 'partial'}<p class="more" data-res="partial">Some data sources did not answer, so this may be incomplete.</p>{/if}{/if}
