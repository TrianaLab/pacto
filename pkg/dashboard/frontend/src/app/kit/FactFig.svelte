<script lang="ts">
  import { teamKey } from '../../lib/team.ts';
  // FactFig (unified audit round 1 of the convergence, target B): the one way markup draws a served fact. It renders the
  // fact's total in its unit, and labels it with the scope, the window and the as-of the server took it over (title and
  // data-fact-*), all read from the fact result itself: nothing here counts or names a unit of its own. '…' while read,
  // 'unknown' when Pacto cannot tell (never 0). bare draws the number alone where the words beside it say what it counts;
  // the unit is still in its label. facts.figures.test.ts fails a served figure drawn any other way (factN, a bare total).
  import { plural, asOfText, fmt } from './kit.ts';
  import type { Fact } from '../data/fact.svelte.ts';
  let { f, bare = false, many, cls = '' }: { f: Fact | null | undefined; bare?: boolean; many?: string; cls?: string } = $props();
  const unit = $derived(f ? plural(f.total, f.unit, many ?? f.many) : '');
  const where = $derived(f ? Object.entries(f.scope ?? {}).filter(([, v]) => v).map(([k, v]) => `${k} ${String(v).split(',').map((x) => (k === 'team' ? teamKey(x) : x)).join(', ')}`).join(', ') || 'everything you can read' : '');
  // one fact is its key over its scope: a figure about one object (an environment, a Stage, a service, a cluster, a data box)
  // names that scope as data-fact-of, so two environments' figures of one key are two facts and one environment's figure is
  // held to one value on every surface and route; a page-wide figure (a team's, a domain's) stays the page's one fact
  const of = $derived(f?.scope && (['object', 'env', 'service', 'cluster', 'configuration'] as const).some((k) => (f.scope as Record<string, unknown>)[k]) ? where : undefined);
  const label = $derived(!f ? 'reading…' : !f.known ? `${f.unit}: unknown, Pacto cannot tell` : [unit, where, f.window ? `over ${f.window}` : '', f.env ? `in ${f.env}` : '', f.asOf ? `as of ${asOfText(f.asOf)}` : ''].filter(Boolean).join(' · '));
</script>

<span class="fact {cls}" data-fact={f?.key} data-fact-value={f?.known ? f.total : undefined} data-fact-of={of} data-fact-unit={f?.unit} data-fact-scope={where || undefined} data-fact-window={f?.window || undefined} data-fact-asof={f?.asOf || undefined} title={label}>{!f ? '…' : !f.known ? 'unknown' : bare ? fmt(f.total) : unit}</span>
