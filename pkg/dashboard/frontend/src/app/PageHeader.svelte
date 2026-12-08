<script lang="ts">
  // The mockup's page header for every route (ph() as renderView and pageHeader() leave it): the title, an optional count,
  // the page's status, what it is (sub) with the as-of time, the page's actions with the Code button when the page has
  // declarations, then the purpose line (frontend-13: one header, so no page drops its as-of or its Code).
  import type { Snippet } from 'svelte';
  import type { CodeSpec } from './ui.svelte.ts';
  import AsOf from './kit/AsOf.svelte';
  import CodeBtn from './kit/CodeBtn.svelte';
  // mid: a control the page puts in the header row before its actions (the mockup's showMount: the Showing filter)
  // status: the chips beside the title (a state, a tag); sub: the facts before the as-of (owner, kind, where it runs)
  // bdi: the title is a name that may run right to left; hClass: the title's class (inferred-h mutes an inferred one)
  type Props = { title: string; n?: string | number; asOf?: string; purpose?: string; code?: CodeSpec | null; actions?: Snippet; mid?: Snippet; status?: Snippet; sub?: Snippet; bdi?: boolean; hClass?: string };
  let { title, n, asOf, purpose, code = null, actions, mid, status, sub, bdi = false, hClass }: Props = $props();
</script>

<div class="ph"><h1 class={hClass}>{#if bdi}<bdi>{title}</bdi>{:else}{title}{/if}</h1>{#if n != null && n !== ''}<span class="n">{n}</span>{/if}{@render status?.()}<span class="asof">{@render sub?.()}<AsOf {asOf} /></span>{@render mid?.()}{#if actions || code}<span class="ph-actions">{@render actions?.()}{#if code}<CodeBtn {code} />{/if}</span>{/if}</div>{#if purpose}<p class="purpose">{purpose}</p>{/if}
