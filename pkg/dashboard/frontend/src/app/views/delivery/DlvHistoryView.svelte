<script lang="ts">
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import { listState, filtered } from '../../kit/readState.ts';
  import { AUD_FILTERS } from '../../data/ax/reads.ts';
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
  import type { AudFilter } from '../../data/ax/reads.ts';
  import type { Route } from '../../router.ts';
  import type { CodeSpec } from '../../ui.svelte.ts';
  let { page, asOf, code = null, route, teams = null }: { page: AuditPage; asOf: string; code?: CodeSpec | null; route: Route; teams?: string[] | null } = $props();
  const events = $derived(page.events ?? []);
  // the Audit log with History's filters, each named (RC33): never the page's whole address, whose free-text search (q) and
  // open record (focus) the Audit log would read as its own. Every Audit log filter is written (Record<AudFilter, string>):
  // one the Audit log gains fails to compile here until History carries it
  const kept = (k: AudFilter) => route.query.get(k) ?? '';
  const audit = $derived(withQ('#/audit', { show: kept('show'), actor: kept('actor'), env: kept('env'), range: kept('range'), from: kept('from'), to: kept('to'), reg: kept('reg'), sig: kept('sig'), obj: kept('obj'), did: kept('did') || DECIDED, type: PROMOTIONS, act: kept('act') } satisfies Record<AudFilter, string>));
</script>

<script module lang="ts">
  // the decisions about changes moving through the ladders, as the Audit log names their kind
  export const PROMOTIONS = 'application/vnd.pacto.decision.v1+json';
  // round 3 W10 (RC33): History counts the decisions about a change moving through the ladders, never the day-2
  // operations (restart, freeze, scale) the same record kind carries, so "188 promotions" counts promotions. Which actions
  // are those decisions is the server's one vocabulary (pkg/auditlog Actions, the verb decided), never a list here
  export const DECIDED = 'decided';
</script>

<!-- R12-17 (RC33): History reads the decisions through the Audit log's one scope (auditQuery: the Showing filter), so it draws the same Showing control as Now and says whose they are --><DlvHead cur="history" purpose="Every promotion and decision of the teams Showing names, newest first." {asOf} {code} {teams} shown />
<TimelineFilters {page} q={route.query} {events} pageKey="hp" />
<div class="card">{#if events.length}<Timeline {events} total={page.total ?? events.length} per={AUD_PER} pageKey="hp" label="promotions" />{:else if listState({ rows: 0, filtered: filtered(route.query, [...AUD_FILTERS.filter((k) => k !== 'show'), 'q']) }) === 'empty'}<!-- R11-11 (RC60): nothing recorded yet is no match: History's filters (the Audit log's, its search) all stand at their default --><Empty title="No promotion recorded yet" why="Pacto has stored no decision about a change moving through the ladders: the first promotion of a service appears here." act={{ label: 'See what is moving now', href: hrefFor('/delivery') }} />{:else}<Empty title="No promotion matches these filters" why="The environment, service and time filters leave none of the promotions History reads." act={{ label: 'Clear the filters', href: hrefFor('/delivery/history') }} />{/if}</div>
<p class="more"><a href={audit} data-hist-audit>Open in Audit log</a></p>
<Cli s="pacto fleet audit --kind {PROMOTIONS} --did {DECIDED}" mcp="pacto_fleet_audit" />
