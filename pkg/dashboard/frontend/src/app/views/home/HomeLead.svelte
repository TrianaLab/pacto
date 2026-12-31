<script lang="ts">
  import FactFig from '../../kit/FactFig.svelte';
  import { figAttrs } from '../../data/figures.ts';
  import { homeScope } from '../../data/shell/home.ts';
  import { fact } from '../../data/fact.svelte.ts';
  // The Home headline (#600 M16 phase 6): the attention total for the scope Home shows, one of the three places the total
  // appears (the Home badge, this line and the team page). Agents get no count. A scope that holds no service (a team
  // nobody is called, V09) draws the shared empty state with Show your team, never another scope's to-dos; an installation
  // that holds no service at all draws the organization's empty state with its first step.
  import { attention, att, fixKey } from '../../data/attention.svelte.ts';
  import Empty from '../../kit/Empty.svelte';
  import { homeHref, scope } from '../../kit/scope.ts';
  import { teamHref } from '../../data/shell/identity.ts';
  const A = $derived(attention());
  // R10-19 (RC15): Home links the reader's own team page (its members, contact line and every service it owns)
  const myTeam = $derived(scope.teams[0] ?? '');
</script>

{#if A?.orgEmpty}<Empty title="Nothing in Pacto yet" why="No service is described or found running yet, so nothing waits for anyone." act={{ label: 'Start a new service', href: '#/offerings?tab=start' }} data-org-empty="1" />{:else if A?.empty}<Empty title="Nothing here for" name={A.label} why=" No service belongs to this scope, so nothing waits for it." act={{ label: 'Show your team', href: homeHref({ show: '', lens: '', team: '' }) }} data-scope-empty="1" />{:else}<p class="home-lead" id="home-lead">{#if A?.viewOnly}You have view-only access, so nothing waits for you.{@const OF = fact(fixKey(true), homeScope())}{#if OF.state === 'known' && OF.total}{' '}<span {...figAttrs(fixKey(true), A.label)}><FactFig f={OF} /></span> in {A.label}, which their owners fix.{/if}{:else if A}{@const TV = fact('todo.view', homeScope())}{#if TV.state === 'known' && TV.total}<b id="home-n" {...figAttrs('todo.view', A.label)}><FactFig f={TV} bare /></b> {TV.total === 1 ? 'thing' : 'things'} to do for {A.label}.{:else if TV.state === 'loading'}<span data-home-reading>Reading what waits for {A.label}…</span>{:else if TV.state !== 'known'}<span {...figAttrs('todo.view', A.label)}>How much waits for {A.label} is unknown.</span>{:else}Nothing to do for {A.label}.{/if}{:else if att.input?.agent}Agents propose; a person decides.{/if}{#if myTeam}{' '}<a href={teamHref(myTeam)} data-home-team>Your team page</a>{/if}</p>{/if}
