<script lang="ts" generics="K extends string">
  // FactList (RC12, lane factunion): the one way a list sits under a figure. It lists the rows of the very answer the
  // figure counts (fact(k, at), pkg/facts), one page at a time from the server (offset and rows), so a heading and the
  // list under it are one population, row for row, at any size. row draws one row (its key, its index in the whole
  // list); list draws a page's rows in a layout of its own (a grouping), still that answer's rows. While read it says
  // so; when Pacto cannot tell it says so; a known empty answer draws none (the caller's Calm or Empty). facts.list.arch
  // fails an {#each} under a figure's heading that iterates anything else.
  import type { Snippet } from 'svelte';
  import { fact, type FactScope, type FactRow, type AtOf } from '../data/fact.svelte.ts';
  import { pageParam } from './kit.ts';
  import Pager from './Pager.svelte';
  import Waiting from './Waiting.svelte';
  type Props = { k: K; per?: number; page?: string; label: string; row?: Snippet<[FactRow, number]>; list?: Snippet<[readonly FactRow[]]>; none?: Snippet; cls?: string; tag?: 'ul' | 'ol' | 'div' } & AtOf<K>;
  let { k, at = {} as FactScope, per = 24, page = 'page', label, row, list, none, cls = 'rows', tag = 'ul' }: Props = $props();
  const p = $derived(pageParam(page));
  // k is checked where it is named (AtOf); here it is any key
  const F = $derived(fact(k as string, { ...at, offset: (p - 1) * per, rows: per }));
</script>

{#if F.state === 'loading'}<Waiting say="Reading {label}…" />{:else if F.state !== 'known'}<p class="more" data-fact-list-unknown={k}>Pacto cannot tell {label}.</p>{:else if !F.total}{@render none?.()}{:else}{#if list}{@render list(F.rows)}{:else}<svelte:element this={tag} class={cls} data-fact-list={k} data-fact-at={JSON.stringify(at)} aria-label={label}>{#each F.rows as r, i (r)}{@render row?.(r, (p - 1) * per + i)}{/each}</svelte:element>{/if}<Pager k={page} n={F.total} {per} {p} {label} />{/if}
