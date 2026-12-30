<script lang="ts">
  import type { FactRow } from '../../data/fact.svelte.ts';
  import { is, wordOf, toneOf } from '../../data/states.ts';
  import FactList from '../../kit/FactList.svelte';
  import FactFig from '../../kit/FactFig.svelte';
  import { versionHref } from '../../kit/entities.ts';
  // Versions (unified audit round 1, U07, RC06): the one versions list of a service or an offering, sorted by semantic
  // version, newest first, each saying where it runs and its state (pkg/facts service.versionStates);
  // what names what the versions are of ('engine' for an offering's engine, so they never read as interface versions).
  import { VERSIONS, verRowOf, type VerRow } from '../../data/shell/entity.ts';
  import { fact } from '../../data/facts.registry.ts';
  // used: what a running version without a named environment reads (an offering's provider version a service uses)
  // of: the service whose versions these are: its one version list (B7, data/api/changes.ts), as Changes reads it
  // of a service, each version's state and where it runs are the server's (pkg/facts service.versionStates: a target reports
  // it or a Stage applied it), never assembled here; an offering's engine is its provider service, read the same way
  // offering: the offering whose engine these versions are: an offering's version opens the offering at its own level, its
  // History (kit/entities versionHref, R4-32), which is one address for every version, so its rows link nowhere and the list
  // links its History once (R16: seven rows all opening one page read as one row); a service's version opens its contract
  // at that version
  let { what = 'Versions', max = 8, more = '', used = 'runs on a target', note = '', of, offering = '' }: { what?: string; max?: number; more?: string; used?: string; note?: string; of: string; offering?: string } = $props();
  // RC99: read through the reactive fact store, so an answer that lands after the first render draws the section
  // the figure and the list read one answer: the one version list's key (data/api/changes.ts VERSIONS), paged by FactList
  const VF = $derived(fact(VERSIONS, { object: of }));

  // RC12: the versions listed are a page of the served service.versionStates rows (kit/FactList), the heading's answer
  const verOf = (x: FactRow): VerRow => verRowOf(x);
  // RC06: a version's state in the server's words and tone (pkg/facts States versionState.state); where it runs leads
  // for a version that runs, and an unlisted state reads unknown, never running
  const said = (r: VerRow) => (is('versionState.state', r.state, 'runs') ? [r.envs.length ? `runs in ${r.envs.join(', ')}` : used, wordOf('versionState.state', r.state)].filter(Boolean).join('; ') : wordOf('versionState.state', r.state));
</script>

<!-- a service's versions draw once the server answered them; while read or unknown the section waits, as the service page's other reads do -->
{#if VF?.state === 'known'}<section class="sec chg-vers" aria-labelledby="vers-h"><h2 id="vers-h" class="h4">{what} <span class="more"><FactFig f={VF} /></span></h2>{#if note}<p class="more">{note}</p>{/if}
  {#if VF}<FactList k={VERSIONS} at={{ object: of }} per={max} page="vvp" label="versions">{#snippet row(x)}{@const r = verOf(x)}<li data-ver={r.state} data-v={r.v}><span class="t1">{#if r.key && !offering}<a href={versionHref('service', of, r.v)}>{r.v}</a>{:else}{r.v}{/if}</span><span class="s"><span class="g g-{toneOf('versionState.state', r.state)}" aria-hidden="true">●</span> {said(r)}</span></li>{/snippet}{#snippet none()}<p class="more">Pacto knows no version of it yet: nothing is published and no target reports one.</p>{/snippet}</FactList>{#if offering}<p class="more"><a href={versionHref('offering', offering)}>See the history</a></p>{:else if more && VF.state === 'known' && VF.total > max}<p class="more"><a href={more}>See the history</a></p>{/if}{/if}
</section>
{/if}
