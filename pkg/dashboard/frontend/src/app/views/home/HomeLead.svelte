<script lang="ts">
  // The Home headline (#600 M16 phase 6): the attention total for the scope Home shows, one of the three places the total
  // appears (the Home badge, this line and the team page). Agents get no count.
  import { attention, att } from '../../data/attention.svelte.ts';
  const A = $derived(attention());
</script>

<p class="home-lead" id="home-lead">{#if A}{#if A.total}<b id="home-n">{A.total}</b> {A.total === 1 ? 'thing' : 'things'} to do for {A.label}.{:else}Nothing to do for {A.label}.{/if}{:else if att.input?.agent}Agents propose; a person decides.{/if}</p>
