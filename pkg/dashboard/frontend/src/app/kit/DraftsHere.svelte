<script lang="ts">
  // The agent drafts of the kinds this page owns (#600 M15l): the same lines as Needs you on Delivery, with Review and
  // publish and Withdraw, so a draft's link always opens a page that shows it. Unread drafts show nothing here: Needs you
  // and its count say they are unknown.
  import { readDrafts, draftNeeds, draftKindsAt, installDrafts } from '../data/api/drafts.ts';
  import { live } from '../../lib/live.svelte.ts';
  import type { BlockDraftList } from '../../lib/api.ts';
  installDrafts();
  let { page }: { page: string } = $props();
  let list = $state<BlockDraftList | null>(null);
  $effect(() => { void live.tick; let gone = false; void readDrafts().then((l) => { if (!gone) list = l; }); return () => { gone = true; }; });
  const kinds = $derived(new Set(draftKindsAt(page)));
  const mine = $derived(draftNeeds(list ? { ...list, drafts: (list.drafts ?? []).filter((d) => kinds.has(d.kind)), hidden: 0 } : null));
</script>

{#if mine.length}<section class="card drafts-here" data-drafts-here={page} aria-labelledby="dh-h"><h2 class="h4" id="dh-h">Agent drafts to review <span class="more">{mine.length}</span></h2><ul class="rows">{#each mine as n (n.key)}<li><span class="t1">{n.title}</span><span class="r">{#each n.acts as [act, label], i (act)}{i ? ' ' : ''}<button type="button" class="btn sm{i ? '' : ' primary'}" data-act={act}>{label}</button>{/each}</span><span class="s">{n.ev}</span></li>{/each}</ul></section>{/if}
