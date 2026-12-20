<script lang="ts">
  // Pending drafts (#600 M15l, services P8): the drafts an agent planned for this object, beside it, with the same Review
  // and publish and Withdraw that Delivery's Needs you offers (the acting kit's draft-publish: and draft-withdraw:). A draft
  // row in Needs you opens this page, so the page names it. kind and name pick the object's drafts; build lists every kind
  // no entity page has (Build's); page lists the kinds a page with no object of its own owns (Settings, Data sources). Nothing pending draws nothing; a read that fails draws nothing either (the drafts are
  // then unknown, never "none pending"), and only Needs you lists what a view hides, as a count.
  import { readDrafts, draftHref, draftKindsAt, draftTitle, draftCredit } from '../data/api/drafts.ts';
  import { cached } from '../data/core.ts';
  import { live } from '../../lib/live.svelte.ts';
  import { localStamp, plural } from './kit.ts';
  import { W } from './words.ts';
  // cold test 13 C26: a draft is named by its title alone, never by its id, which the person has no use for
  const up = (x: string) => x[0].toUpperCase() + x.slice(1);
  let { kind = '', name = '', build = false, page = '' }: { kind?: string; name?: string; build?: boolean; page?: string } = $props();
  let ans = $state<Awaited<ReturnType<typeof readDrafts>>>(null);
  $effect(() => { void live.tick; let on = true; void cached('drafts:pending', readDrafts).then((a) => { if (on) ans = a; }); return () => { on = false; }; });
  const kinds = $derived(new Set(draftKindsAt(page)));
  const mine = $derived((ans?.drafts ?? []).filter((d) => (build ? draftHref(d) === '#/build' : page ? kinds.has(d.kind) : d.kind === kind && d.name === name)));
  const hid = $derived(kind || (build ? 'build' : page.replace(/\W/g, '')));
</script>

{#if mine.length}<section class="card pend-drafts" aria-labelledby="pd-h-{hid}"><h2 class="h4" id="pd-h-{hid}">{W.pendingDrafts} <span class="more">{mine.length}{ans?.nextCursor ? ' on the first page of drafts' : ''}</span></h2>
  <ul class="rows">{#each mine as d (d.id)}<li data-draft={d.id}><span class="t1">{draftTitle(d)}</span><span class="r"><button type="button" class="btn sm primary" data-act="draft-publish:{d.id}" disabled={!!d.notPublishable} aria-describedby={d.notPublishable ? `pd-why-${d.id}` : undefined}>Review and publish</button> <button type="button" class="btn sm" data-act="draft-withdraw:{d.id}">Withdraw</button></span><span class="s">{up(draftCredit(d))} and never applied; a person signs it before {localStamp(d.expiresAt)}</span>{#if d.notPublishable}<span class="s" id="pd-why-{d.id}" data-not-publishable>{up(d.notPublishable)}.</span>{/if}</li>{/each}</ul>
  {#if build && mine.length > 8}<p class="more">{plural(mine.length, 'draft')} wait here; Needs you lists them too.</p>{/if}</section>{/if}
