<script lang="ts">
  // The mockup's viewFeed(): every change in your scope over a window, filtered by type and paged; the counts per type and
  // the hidden count are the server's, so a change you may not see is counted, never named. A window the dashboard does
  // not fully remember says so, and so does a delivery history it could not read.
  import PageHeader from '../../PageHeader.svelte';
  import FeedList from './FeedList.svelte';
  import { fmt, plural, withQ, pathOf, asOfText } from '../../kit/kit.ts';
  import { scopeLabel } from '../../kit/scope.ts';
  import { lastVisit, isNew } from '../../../lib/lastVisit.ts';
  import { FEED_TYPES, FEED_WINDOWS, type FeedPage } from '../../data/api/home.ts';
  import type { Route } from '../../router.ts';
  type Props = { feed: FeedPage; window: string; type: string; page: number; route: Route };
  let { feed, window: w, type: ty, page }: Props = $props();
  const fresh = $derived(feed.rows.filter((e) => isNew(e.at)).length);
</script>

<PageHeader title="What changed" n={plural(feed.total, 'change')} asOf={feed.asOf} purpose="Every change in your scope." />
<p class="more">{scopeLabel()} · {#if lastVisit}since your last visit at {asOfText(lastVisit)}: {fresh} new{:else}this is your first visit, so no change is marked new{/if}{#if feed.hidden}{' · '}{plural(feed.hidden, 'change')} about entities you may not see{/if}</p>
{#if !feed.complete}<p class="more">Pacto remembers changes from {asOfText(feed.since)}: an earlier change in this window is unknown.{#each feed.limitations as l (l)} {l}{/each}</p>{/if}
<div class="bar"><span class="seg" role="group" aria-label="Window">{#each FEED_WINDOWS as x (x)}<a class="segb" href={withQ(pathOf(), { w: x, fp: '' })} aria-current={w === x ? 'true' : undefined}>Last {x}</a>{/each}</span><span class="agg">{#each FEED_TYPES as t (t)}<a class="aggb" href={withQ(pathOf(), { ty: ty === t ? '' : t, typ: '', fp: '' })} aria-current={ty === t ? 'true' : undefined}>{t} <b>{fmt(feed.counts[t] ?? 0)}</b></a>{/each}</span></div>
<FeedList rows={feed.rows} total={feed.total} per={30} key="fp" {page} />
