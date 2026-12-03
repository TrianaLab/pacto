<script lang="ts">
  // One anatomy for every list page (#600 page frame): the title and its one-line purpose
  // from ROUTE_REGISTRY, then in order the header chips, the headline, the context bar,
  // the figure, Needs attention, the folds and the table toggle, and last the same answer
  // from a terminal or an agent. A page fills the slots it has.
  import type { Snippet } from 'svelte';
  import type { Route } from '../lib/router.ts';
  import { ROUTE_REGISTRY } from '../lib/routes.ts';
  // @ts-expect-error PageHeader is untyped Svelte
  import PageHeader from './PageHeader.svelte';
  // @ts-expect-error Breadcrumbs is untyped Svelte
  import Breadcrumbs from './Breadcrumbs.svelte';

  let {
    view, title = '', asOf = '', revalidating = false, backdrop = false, actions = [], trail = [], state = '', eyebrow = '',
    chips, headline, context, figure, attention, folds, table, children, tools,
  }: {
    view: Route['view'];
    title?: string;
    /** The header's snapshot age, poll state, landing backdrop and links (PageHeader). */
    asOf?: string; revalidating?: boolean; backdrop?: boolean; actions?: { href: string; label: string; button?: boolean }[];
    /** The breadcrumb above the title, the header's state (an entity's worst status part) and its eyebrow. */
    trail?: { label: string; href?: string }[]; state?: string; eyebrow?: string;
    chips?: Snippet; headline?: Snippet; context?: Snippet; figure?: Snippet;
    attention?: Snippet; folds?: Snippet; table?: Snippet; children?: Snippet;
    /** The rest of the header action row: { } Code and the like (#600 P37c). */
    tools?: Snippet;
  } = $props();

  const info = $derived(ROUTE_REGISTRY[view]);
</script>

<div class="product-page list-page" data-view={view}>
  <Breadcrumbs {trail} />
  <PageHeader title={title || info.title} subtitle={info.purpose} {asOf} {revalidating} {backdrop} {actions} {state} {eyebrow} {tools}>{@render chips?.()}</PageHeader>
  {@render headline?.()}
  {@render context?.()}
  {@render figure?.()}
  {@render attention?.()}
  {@render children?.()}
  {@render folds?.()}
  {@render table?.()}
  {#if info.cli && info.mcp}
    <p class="lp-agent t-meta" data-testid="same-answer">Same answer from an agent or a terminal: <code>pacto {info.cli}</code> or <code>{info.mcp}</code></p>
  {/if}
</div>

<style>
  .list-page { display: flex; flex-direction: column; gap: var(--sp-4); min-inline-size: 0; }
  .lp-agent { margin: 0; overflow-wrap: anywhere; }
</style>
