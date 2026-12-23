<script lang="ts">
  // timeline() (#600 M16 phase 5): the one list of events. The Audit log and every page's own history (kit/AuditSection)
  // draw these rows: a sentence each, newest first, expanding to before and after, the digest and the signature chain.
  // Its filters (kit/TimelineFilters) write the address, so the Audit log and an embedded Timeline with the same filter
  // read the same events. total and pageKey: a list the server pages (the Audit log); without them the
  // list is the events given (an embedded Timeline's newest few). object (flow audit C5): only the events about that
  // object id, so a page's own history never shows an unrelated event; each row opens its Audit log record.
  import AudRow from './AudRow.svelte';
  import PagedList from './PagedList.svelte';
  import type { AuditEvent } from '../data/api/audit.ts';
  // back: the object a per-object section is about; each row then opens its own record with the way back to it (R6-16)
  type Props = { events: AuditEvent[]; object?: string; mini?: boolean; home?: string; back?: string; total?: number; per?: number; pageKey?: string; label?: string };
  let { events: all, object = '', mini = false, home = '', back = '', total, per = 25, pageKey = 'ap', label = 'events' }: Props = $props();
  const events = $derived(object ? all.filter((e) => e.object === object) : all);
  // the event before each one on the same object, from the same list, for before and after
  const prevOf = (i: number) => { const e = events[i]; return events.slice(i + 1).find((x) => x.object === e.object && x.kind === e.kind && !!x.tags?.length) ?? null; };
  const idx = $derived(new Map(events.map((e, i) => [e.digest, i])));
  const byDigest = $derived(new Map(all.map((e) => [e.digest, e])));
</script>

{#snippet row(e: AuditEvent)}<AudRow {e} {mini} {home} {back} prev={prevOf(idx.get(e.digest) ?? 0)} subj={e.subject ? byDigest.get(e.subject) ?? null : null} />{/snippet}
{#if total != null && !object}<PagedList items={events} {row} key={pageKey} {per} {total} {label} cls="aud-list" />
{:else}<ul class="aud-list aud-mrows" aria-label={label}>{#each events as e (e.digest)}{@render row(e)}{/each}</ul>{/if}
