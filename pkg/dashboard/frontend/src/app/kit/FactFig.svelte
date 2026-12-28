<script lang="ts">
  import { teamKey } from '../../lib/team.ts';
  // FactFig (unified audit round 1 of the convergence, target B): the one way markup draws a served fact. It renders the
  // fact's total in its unit, and labels it with the scope, the window and the as-of the server took it over (title and
  // data-fact-*), all read from the fact result itself: nothing here counts or names a unit of its own. '…' while read,
  // 'unknown' when Pacto cannot tell (never 0). bare draws the number alone where the words beside it say what it counts;
  // the unit is still in its label. facts.figures.test.ts fails a served figure drawn any other way (factN, a bare total).
  import { plural, asOfText, fmt } from './kit.ts';
  import type { Fact } from '../data/fact.svelte.ts';
  let { f, bare = false, many, cls = '' }: { f: Fact; bare?: boolean; many?: string; cls?: string } = $props();
  const unit = $derived(f.state === 'known' ? plural(f.total, f.unit, many ?? f.many) : undefined);
  const where = $derived(f.state !== 'loading' ? Object.entries(f.scope ?? {}).filter(([, v]) => v).map(([k, v]) => `${k} ${String(v).split(',').map((x) => (k === 'team' ? teamKey(x) : x)).join(', ')}`).join(', ') || 'everything you can read' : '');
  // one fact is its key over its scope: a figure about one object (an environment, a Stage, a service, a cluster, a data box)
  // names that scope as data-fact-of, so two environments' figures of one key are two facts and one environment's figure is
  // held to one value on every surface and route; a page-wide figure (a team's, a domain's) stays the page's one fact
  const of = $derived(f.state !== 'loading' && f.scope && (['object', 'env', 'service', 'cluster', 'configuration'] as const).some((k) => (f.scope as Record<string, unknown>)[k]) ? where : undefined);
  const label = $derived(f.state === 'loading' ? 'reading…' : f.state !== 'known' ? `${f.unit}: unknown, Pacto cannot tell` : [unit, where, f.window ? `over ${f.window}` : '', f.env ? `in ${f.env}` : '', f.asOf ? `as of ${asOfText(f.asOf)}` : ''].filter(Boolean).join(' · '));
  const at = $derived(f.state === 'loading' ? undefined : f);
  // data-fact-at: the scope the server took the figure over, whole (the behavioural detector reads the served fact again with it)
  const atJson = $derived(at ? JSON.stringify(at.scope ?? {}) : undefined);
</script>

<span class="fact {cls}" data-fact={f.key} data-fact-value={f.state === 'known' ? f.total : undefined} data-fact-of={of} data-fact-at={atJson} data-fact-unit={at?.unit} data-fact-scope={where || undefined} data-fact-window={at?.window || undefined} data-fact-asof={at?.asOf || undefined} title={label}>{f.state === 'loading' ? '…' : f.state !== 'known' ? 'unknown' : bare ? fmt(f.total) : unit}</span>
