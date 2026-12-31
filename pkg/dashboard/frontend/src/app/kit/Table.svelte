<script module lang="ts">
  import type { Snippet } from 'svelte';
  export type Col<T> = { l: string; w?: string; num?: boolean; hideS?: boolean; v?: (r: T) => string | number; cell?: Snippet<[T]>; t?: (r: T) => string };
</script>

<script lang="ts" generics="R extends { _muted?: boolean }">
  // table(): a paged table, fixed layout, truncation with the full value in title; the narrow form stacks
  // into cards. A column gives its value as text (v, also its title) or as a cell snippet (with t for the title).
  import { fmt, plural, withQ, pathOf } from './kit.ts';
  type Props = { cols: Col<R>[]; rows: R[]; page?: number; base?: string; label?: string; total?: number; pageKey?: string; per?: number };
  let { cols, rows, page = 1, base = '', label = 'Rows', total, pageKey = 'page', per = 50 }: Props = $props();
  // per: a table over a server page uses that page's size, so the table and the list it mirrors page together
  const PAGE = $derived(per);
  const N = $derived(total ?? rows.length);
  const pages = $derived(Math.max(1, Math.ceil(N / PAGE)));
  const p = $derived(Math.min(pages, Math.max(1, page)));
  const slice = $derived(total != null ? rows : rows.slice((p - 1) * PAGE, p * PAGE));
  const nums = $derived.by(() => { const out: number[] = []; for (const i of [1, p - 1, p, p + 1, pages]) if (i >= 1 && i <= pages && !out.includes(i)) out.push(i); return out.sort((a, b) => a - b); });
  const title = (c: Col<R>, r: R) => { if (c.t) return c.t(r); const v = c.v?.(r); return typeof v === 'string' ? v : ''; };
  const go = (i: number) => (location.hash = withQ(pathOf(), { [pageKey]: i }));
</script>

<!-- a skipped run of pages is an ellipsis inside the next page's button, so the buttons keep one gap (list-rhythm) -->{#snippet btn(i: number, skip = false)}<button type="button" data-page={i} data-pager={pageKey} aria-current={i === p ? 'page' : undefined} aria-label="Page {i}" onclick={() => go(i)}>{#if skip}<span class="pg-skip" aria-hidden="true">…</span>{/if}{i}</button>{/snippet}
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div class="tw" tabindex="0" role="region" aria-label={label}><table class="t stack"><thead><tr>{#each cols as c, i (i)}<th scope="col" style="width:{c.w || 'auto'}" class={c.num ? 'num' : ''}>{c.l}</th>{/each}</tr></thead><tbody>{#each slice as r, j (j)}<tr class={r._muted ? 'muted' : ''}>{#each cols as c, i (i)}<td class="{i === 0 ? 'nm' : ''} {c.num ? 'num' : ''} {c.hideS ? 'hide-s' : ''}" data-k={i ? c.l : undefined} title={title(c, r) || undefined}>{#if c.cell}{@render c.cell(r)}{:else}{c.v?.(r)}{/if}</td>{/each}</tr>{/each}</tbody></table></div>{#if pages > 1}<div class="pager" data-base={base} data-key={pageKey}><span>{fmt((p - 1) * PAGE + 1)}–{fmt(Math.min(N, p * PAGE))} of {fmt(N)}</span><span class="sp" role="navigation" aria-label="{label} table pages"><button type="button" data-page={p - 1} data-pager={pageKey} data-step="prev" disabled={p === 1} aria-label="Previous page" onclick={() => go(p - 1)}>‹</button>{#each nums as i, k (i)}{@render btn(i, !!k && i - nums[k - 1] > 1)}{/each}<button type="button" data-page={p + 1} data-pager={pageKey} data-step="next" disabled={p === pages} aria-label="Next page" onclick={() => go(p + 1)}>›</button></span></div>{:else}<div class="pager"><span>{plural(N, 'row')}</span></div>{/if}
