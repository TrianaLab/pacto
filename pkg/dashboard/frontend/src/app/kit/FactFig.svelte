<script module lang="ts">
  import { teamKey } from '../../lib/team.ts';
  import { plural, asOfText, fmt } from './kit.ts';
  import type { Fact } from '../data/fact.svelte.ts';
  import { SCOPE } from './scope.ts';
  // ORG_WIDE: a fact the server took over no team and no one thing (a fleet key, the reader's own offerings) counts the whole
  // organization. Under a team Showing (Showing your team or teams you picked) it stays drawn, and says so in words, so it
  // never reads as the team's figure; under Showing everything it is the page's own scope and says nothing more
  export const ORG_WIDE = 'across the organization';
  const NARROWS = ['team', 'domain', 'object', 'service', 'cluster', 'configuration'] as const;
  export const orgWide = (f: Fact): boolean => f.state !== 'loading' && SCOPE.get() !== 'fleet' && !NARROWS.some((k) => (f.scope as Record<string, unknown> | undefined)?.[k]);
  // factScopeSaid: the scope a fact was taken over, in words ('' while it is read)
  const factScopeSaid = (f: Fact): string => (f.state !== 'loading' ? (orgWide(f) ? ORG_WIDE : Object.entries(f.scope ?? {}).filter(([, v]) => v).map(([k, v]) => `${k} ${String(v).split(',').map((x) => (k === 'team' ? teamKey(x) : x)).join(', ')}`).join(', ') || 'everything you can read') : '');
  // factAttrs (R16): the data-fact-* a served figure carries, read from the fact result itself, for FactFig and for any element
  // that draws a fact in its own words (a sentence, a disc, a chip): one fact is its key over its scope. A figure about one
  // object (an environment, a Stage, a service, a cluster, a data box) names that scope as data-fact-of, so two
  // environments' figures of one key are two facts; data-fact-at is the scope the server took it over, whole (the
  // behavioural detector reads the served fact again with it, and never compares two scopes as one fact)
  export function factAttrs(f: Fact) {
    const where = factScopeSaid(f);
    const at = f.state === 'loading' ? undefined : f;
    const of = at && at.scope && (['object', 'env', 'service', 'cluster', 'configuration'] as const).some((k) => (at.scope as Record<string, unknown>)[k]) ? where : undefined;
    return { 'data-fact': f.key, 'data-fact-value': f.state === 'known' ? f.total : undefined, 'data-fact-of': of, 'data-fact-at': at ? JSON.stringify(at.scope ?? {}) : undefined, 'data-fact-unit': at?.unit, 'data-fact-scope': where || undefined, 'data-fact-window': at?.window || undefined, 'data-fact-asof': at?.asOf || undefined };
  }
</script>

<script lang="ts">
  // FactFig (unified audit round 1 of the convergence, target B): the one way markup draws a served fact. It renders the
  // fact's total in its unit, and labels it with the scope, the window and the as-of the server took it over (title and
  // data-fact-*, factAttrs), all read from the fact result itself: nothing here counts or names a unit of its own. '…'
  // while read, 'unknown' when Pacto cannot tell (never 0). bare draws the number alone where the words beside it say what
  // it counts (never for a key with registry words, says); the unit is still in its label. An organization-wide figure under a
  // team Showing says ORG_WIDE after its unit; a bare one leaves it to the words beside it, as it leaves its unit (its label
  // and data-fact-scope still say it). facts.figures.test.ts fails a served figure drawn any other way (factN, a bare total).
  let { f, bare = false, many, cls = '' }: { f: Fact; bare?: boolean; many?: string; cls?: string } = $props();
  // a key the registry counts by its own words (FactDef.says: todo.fix, problems.open, services.problem) draws them always, bare
  // or not: its number never stands beside another key's as one count (facts.population.test.ts)
  const unit = $derived(f.state === 'known' ? (f.says ? plural(f.total, ...f.says) : plural(f.total, f.unit, many ?? f.many)) : undefined);
  const where = $derived(factScopeSaid(f));
  const label = $derived(f.state === 'loading' ? 'reading…' : f.state !== 'known' ? `${f.unit}: unknown, Pacto cannot tell` : [unit, where, f.window ? `over ${f.window}` : '', f.env ? `in ${f.env}` : '', f.asOf ? `as of ${asOfText(f.asOf)}` : ''].filter(Boolean).join(' · '));
</script>

<!-- a figure still read is busy (aria-busy, as kit/Waiting marks a part still read): a page never reports drawn while a
     figure will still grow from '…' to its words and move what sits beside it (stress build-path: the ladder legend) -->
<span class="fact {cls}" {...factAttrs(f)} title={label} aria-busy={f.state === 'loading' ? 'true' : undefined}>{f.state === 'loading' ? '…' : f.state !== 'known' ? 'unknown' : bare && !f.says ? fmt(f.total) : unit}{#if !bare && orgWide(f)}<span class="fact-org">{' '}{ORG_WIDE}</span>{/if}</span>
