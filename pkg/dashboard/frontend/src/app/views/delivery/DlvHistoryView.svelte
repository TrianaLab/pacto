<script lang="ts">
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import { listState, filtered, TIMELINE_FILTERS } from '../../kit/readState.ts';
  // dlvHistoryView() (#600 M16 phase 8): Delivery's History is the Timeline filtered to promotions: every decision Pacto
  // stored about a change on its way through the ladders (requested, approved, rejected, refused, promoted), newest first,
  // with the Timeline's Who, Where and When. The Audit log with the same filters reads the same events.
  import DlvHead from './DlvHead.svelte';
  import Timeline from '../../kit/Timeline.svelte';
  import TimelineFilters from '../../kit/TimelineFilters.svelte';
  import Cli from '../../kit/Cli.svelte';
  import { withQ } from '../../kit/kit.ts';
  import { AUD_PER } from '../../data/delivery.ts';
  import type { AuditPage } from '../../data/api/audit.ts';
  import type { Route } from '../../router.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  let { page, asOf, code = null, route, teams = null }: { page: AuditPage; asOf: string; code?: CodeSpec | null; route: Route; teams?: string[] | null } = $props();
  const events = $derived(page.events ?? []);
  const audit = $derived(withQ('#/audit', { ...Object.fromEntries(route.query), type: PROMOTIONS, act: route.query.get('act') || PROMOTION_ACTS.join(','), hp: '' }));
</script>

<script module lang="ts">
  // the decisions about changes moving through the ladders, as the Audit log names their kind
  export const PROMOTIONS = 'application/vnd.pacto.decision.v1+json';
  // round 3 W10 (RC33): History counts the decisions about a change moving through the ladders, never the day-2
  // operations (restart, freeze, scale) the same record kind carries, so "188 promotions" counts promotions
  // the recorder names a promotion by its operation type ('promote', pkg/deliveryrecord: path.Base of the type id); the
  // browser demo's records say 'promoted'
  export const PROMOTION_ACTS = ['requested', 'approved', 'rejected', 'refused', 'promoted', 'promote'];
</script>

<!-- R4-20 (RC32): History reads every team's decisions, so it claims no Showing it does not apply --><DlvHead cur="history" purpose="Every promotion and decision of every team, newest first." {asOf} {code} />
<TimelineFilters {page} q={route.query} {events} pageKey="hp" />
<div class="card">{#if events.length}<Timeline {events} total={page.total ?? events.length} per={AUD_PER} pageKey="hp" label="promotions" />{:else if listState({ rows: 0, filtered: filtered(route.query, TIMELINE_FILTERS) }) === 'empty'}<!-- R11-11 (RC60): nothing recorded yet is no match --><Empty title="No promotion recorded yet" why="Pacto has stored no decision about a change moving through the ladders: the first promotion of a service appears here." act={{ label: 'See what is moving now', href: hrefFor('/delivery') }} />{:else}<Empty title="No promotion matches these filters" why="The environment, service and time filters leave none of the promotions History reads." act={{ label: 'Clear the filters', href: hrefFor('/delivery/history') }} />{/if}</div>
<p class="more"><a href={audit} data-hist-audit>Open in Audit log</a></p>
<Cli s="pacto fleet audit --kind {PROMOTIONS} --action {PROMOTION_ACTS.join(',')}" mcp="pacto_fleet_audit" />
