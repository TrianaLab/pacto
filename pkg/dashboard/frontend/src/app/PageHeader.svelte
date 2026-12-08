<script lang="ts">
  // The mockup's page header for every route (ph() as renderView and pageHeader() leave it): the title, an optional count,
  // the page's status, what it is (sub) with the as-of time, the page's actions with the Code button when the page has
  // declarations, then the purpose line (frontend-13: one header, so no page drops its as-of or its Code).
  import type { Snippet } from 'svelte';
  import type { CodeSpec } from './ui.svelte.ts';
  import AsOf from './kit/AsOf.svelte';
  import CodeBtn from './kit/CodeBtn.svelte';
  // mid: a control the page puts in the header row before its actions (the mockup's showMount: the Showing filter)
  // status: the chips beside the title (a state, a tag); sub: the facts before the as-of (owner, kind, where it runs);
  // tail: what follows the as-of (Home's sources count); lead: what stands before the title (a person's avatar);
  // heading: what follows the title inside the h1 (a contract's version); actions2: a second action group on its own
  // bdi: the title is a name that may run right to left; hClass: the title's class (inferred-h mutes an inferred one);
  // hId: the title's id; focusable: a page moves focus to its title (tabindex -1)
  type Props = {
    title: string; n?: string | number; asOf?: string; purpose?: string; code?: CodeSpec | null;
    actions?: Snippet; actions2?: Snippet; mid?: Snippet; status?: Snippet; sub?: Snippet; tail?: Snippet; lead?: Snippet; heading?: Snippet;
    bdi?: boolean; hClass?: string; hId?: string; focusable?: boolean;
  };
  let { title, n, asOf, purpose, code = null, actions, actions2, mid, status, sub, tail, lead, heading, bdi = false, hClass, hId, focusable = false }: Props = $props();
</script>

<div class="ph">{@render lead?.()}<!-- svelte-ignore a11y_no_noninteractive_tabindex (only ever -1) --><h1 class={hClass} id={hId} tabindex={focusable ? -1 : undefined}>{#if bdi}<bdi>{title}</bdi>{:else}{title}{/if}{@render heading?.()}</h1>{#if n != null && n !== ''}<span class="n">{n}</span>{/if}{@render status?.()}<span class="asof">{@render sub?.()}<AsOf {asOf} />{@render tail?.()}</span>{@render mid?.()}{#if actions || code}<span class="ph-actions">{@render actions?.()}{#if code}<CodeBtn {code} />{/if}</span>{/if}{#if actions2}<span class="ph-actions">{@render actions2()}</span>{/if}</div>{#if purpose}<p class="purpose">{purpose}</p>{/if}
