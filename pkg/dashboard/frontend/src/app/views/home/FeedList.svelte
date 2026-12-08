<script lang="ts">
  // The mockup's feedList(): one paged list of changes, newest first, each linking to its entity; a change after the
  // reader's last visit carries "new". The pager is the mockup's pagedList() markup (data-pager, Previous and Next).
  import { stamp as kitStamp } from '../../kit/kit.ts';
  import Pager from '../../kit/Pager.svelte';
  import { isNew } from '../../../lib/lastVisit.ts';
  import type { FeedRow } from '../../data/api/home.ts';
  type Props = { rows: FeedRow[]; total: number; per: number; key: string; page: number; label?: string };
  let { rows, total, per, key, page, label = 'changes' }: Props = $props();
  const pages = $derived(Math.max(1, Math.ceil(total / per)));
  const p = $derived(Math.min(pages, Math.max(1, page || 1)));
  const sl = $derived(rows.slice((p - 1) * per, p * per));
  // the mockup's stamp: "MM-DD HH:MM" on the reader's clock, as the header's as-of reads
  const stamp = (at: string) => kitStamp(at, 'short');
</script>

<ul class="plist" aria-label={label}>{#each sl as e (e.key)}{@const n = isNew(e.at)}<li class={n ? 'new' : ''}><span class="k"><time datetime={e.at}>{stamp(e.at)}</time> {#if n}<span class="tag acc">new</span>{/if}</span><span class="tag">{e.type}</span><span style="grid-column:span 2">{#if e.href}<a href={e.href}>{e.text}</a>{:else}{e.text}{/if}</span></li>{/each}</ul><Pager k={key} n={total} {per} {p} {label} />
