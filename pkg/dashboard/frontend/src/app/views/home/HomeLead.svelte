<script lang="ts">
  import { countOf } from '../../data/facts.registry.ts';
  // The Home headline (#600 M16 phase 6): the attention total for the scope Home shows, one of the three places the total
  // appears (the Home badge, this line and the team page). Agents get no count. A scope that holds no service (a team
  // nobody is called, V09) draws the shared empty state with Show your team, never another scope's to-dos.
  import { attention, att } from '../../data/attention.svelte.ts';
  import Empty from '../../kit/Empty.svelte';
  import { homeHref } from '../../kit/scope.ts';
  const A = $derived(attention());
</script>

{#if A?.empty}<Empty title="Nothing here for" name={A.label} why=" No service belongs to this scope, so nothing waits for it." act={{ label: 'Show your team', href: homeHref({ show: '', lens: '', team: '' }) }} data-scope-empty="1" />{:else}<p class="home-lead" id="home-lead">{#if A?.viewOnly}You have view-only access, so nothing waits for you.{#if A.fix.length} {A.fix.length === 1 ? 'One problem' : `${countOf(A.fix)} problems`} in {A.label}, which their owners fix.{/if}{:else if A}{#if A.total}<b id="home-n">{A.total}</b> {A.total === 1 ? 'thing' : 'things'} to do for {A.label}.{:else}Nothing to do for {A.label}.{/if}{:else if att.input?.agent}Agents propose; a person decides.{/if}</p>{/if}
