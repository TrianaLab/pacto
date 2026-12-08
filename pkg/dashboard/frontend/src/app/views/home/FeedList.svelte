<script lang="ts">
  // The mockup's feedList(): one paged list of changes, newest first, each linking to its entity; a change after the
  // reader's last visit carries "new". The pager is the mockup's pagedList() markup (data-pager, Previous and Next).
  import { fmt, withQ, pathOf, stamp as kitStamp } from '../../kit/kit.ts';
  import { isNew } from '../../../lib/lastVisit.ts';
  import type { FeedRow } from '../../data/api/home.ts';
  type Props = { rows: FeedRow[]; total: number; per: number; key: string; page: number; label?: string };
  let { rows, total, per, key, page, label = 'changes' }: Props = $props();
  const pages = $derived(Math.max(1, Math.ceil(total / per)));
  const p = $derived(Math.min(pages, Math.max(1, page || 1)));
  const sl = $derived(rows.slice((p - 1) * per, p * per));
  // the mockup's stamp: "MM-DD HH:MM" on the reader's clock, as the header's as-of reads
  const stamp = (at: string) => kitStamp(at, 'short');
  const go = (i: number) => (location.hash = withQ(pathOf(), { [key]: i }));
</script>

<ul class="plist" aria-label={label}>{#each sl as e (e.key)}{@const n = isNew(e.at)}<li class={n ? 'new' : ''}><span class="k"><time datetime={e.at}>{stamp(e.at)}</time> {#if n}<span class="tag acc">new</span>{/if}</span><span class="tag">{e.type}</span><span style="grid-column:span 2">{#if e.href}<a href={e.href}>{e.text}</a>{:else}{e.text}{/if}</span></li>{/each}</ul>{#if pages > 1}<div class="pager" data-key={key}><span>{fmt((p - 1) * per + 1)}–{fmt(Math.min(total, p * per))} of {fmt(total)} {label}</span><span class="sp" role="navigation" aria-label="{label} pages"><button type="button" data-page={p - 1} data-pager={key} data-step="prev" disabled={p === 1} aria-label="Previous page" onclick={() => go(p - 1)}>‹</button><span>page {p} of {pages}</span><button type="button" data-page={p + 1} data-pager={key} data-step="next" disabled={p === pages} aria-label="Next page" onclick={() => go(p + 1)}>›</button></span></div>{/if}
