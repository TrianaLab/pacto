<script lang="ts">
  import { teamKey } from '../../../lib/team.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { is, toneOf } from '../../data/states.ts';
  import { hrefFor } from '../../router.ts';
  import Empty from '../../kit/Empty.svelte';
  import LoadError from '../../kit/LoadError.svelte';
  import { failureOf } from '../../data/errors.ts';
  import { callerWord, planWord, reposOf, type ReposAnswer } from '../../data/ax/reads.ts';
  // srcRepos() (#600 M16 phase 11): Data sources > Repositories, the repositories that publish contracts and whether their
  // CI calls Pacto (the repository kind, 508-S9), searchable and filtered from the address (?rq=, ?rf=).
  import Fig from '../../kit/Fig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import Fsegs from '../entity/Fsegs.svelte';
  import Filt from '../entity/Filt.svelte';
  import PagedList from '../../kit/PagedList.svelte';
  import Sw from '../../kit/Sw.svelte';
  import { fmt, plural } from '../../kit/kit.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  let { hash }: { hash: string } = $props();
  const p = $derived((void hash, new URLSearchParams(hash.split('?')[1] || '')));
  let repos = $state<ReposAnswer | null>(null);
  let reposErr = $state<unknown>(null);
  let again = $state(0);
  $effect(() => {
    const t = p.get('rq') ?? '', rf = p.get('rf') ?? '';
    void again;
    let gone = false;
    reposOf(t, rf).then((r) => { if (!gone) { repos = r; reposErr = null; } }, (e) => { if (!gone) reposErr = e ?? new Error('read failed'); });
    return () => { gone = true; };
  });
  // the adoption gap is the served todo.repositories (pkg/facts), the figure the To do, MCP and the CLI say
  const NC = $derived(fact('todo.repositories', homeScope()));
  const reposAns = $derived.by(() => { const t = repos?.tally; if (!repos || !t) return ''; return `${plural(repos.all, 'repository', 'repositories')}: ${fmt(t.byCaller.workflow)} run Pacto in CI from their own workflow, ${fmt(t.byCaller.old)} use the retired pacto-actions, no CI run for ${factSaid(NC, 'repositories')} with a pacto.yaml (an adoption gap)${t.byCaller.unknown ? `, and for ${fmt(t.byCaller.unknown)} Pacto cannot tell` : ''}.`; });
</script>

  <section class="sec" id="src-repos" aria-label="Repositories">{#if reposErr}<LoadError f={failureOf(reposErr)} retry={() => again++} data-repos-err="1" /><p class="more">Pacto could not read the repositories, so which repositories publish contracts and run Pacto in CI is unknown.</p>{:else if repos}{@const t = repos.tally}<Fig question="Which repositories publish contracts, and is their CI connected?" answer={reposAns} key={false}><Fsegs key="rf" opts={[['workflow', 'CI from its own workflow', t?.byCaller.workflow], ['old', 'CI on an old version (pacto-actions) · move to v5', t?.byCaller.old], ['gap', '▲ No CI run', NC?.state === 'known' ? NC.total : undefined], ['blocked', '✕ last plan blocked', t?.byPlan.blocked], ['unverified', '? unverified', t?.byPlan.unverified]]} /><div class="bar"><Filt key="rq" ph="Search {fmt(repos.all)} repositories" /></div></Fig>
    <!-- RC12: the list is the repositories read (its search and filters), drawn after the figure whose answer counts the
         served adoption gap, never under it -->
    {#if repos.rows.length}<PagedList items={repos.rows} key="rpp" per={25} label="repositories">{#snippet row(r)}<li><span class="k"><a href="#/repositories/{r.k}" title={r.k}>{r.k}</a></span><span>{#if is('repo.caller', r.caller, 'norun')}<span class="g g-warn">▲</span> {/if}{callerWord(r.caller)}</span><span>{#if is('ciPlan.state', r.plan, 'norun')}<span class="more">{planWord(r.plan)}</span>{:else}<Sw status={toneOf('ciPlan.state', r.plan)} word={planWord(r.plan)} />{/if}</span><span>{r.n == null ? 'services unknown' : plural(r.n, 'service')}{r.owners.length ? ' · ' + r.owners.slice(0, 2).map(teamKey).join(', ') : ''}</span></li>{/snippet}</PagedList>{#if repos.total > repos.rows.length}<p class="more">More repositories match than this page lists; search to narrow them.</p>{/if}
    {:else}<Empty title="No repository in this view matches" why="the filter keeps none of the repositories Pacto read." act={{ label: 'Show every repository', href: hrefFor('/sources/repositories') }} />{/if}{#if repos.partial}<p class="more">Pacto read part of the fleet: a repository it does not list is unknown.</p>{/if}{:else}<p class="more">Reading the repositories…</p>{/if}</section>
