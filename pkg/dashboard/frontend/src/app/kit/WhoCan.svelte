<script lang="ts">
  // WhoCan (unified audit round 1, U02, RC02): what a person who may not take an action sees in its place. It names who
  // can and offers Ask them, which opens that team's page with its contact routes. The reason comes from the one
  // permission check (lib/session.svelte.ts access), so every page says it the same way.
  import { access } from '../../lib/session.svelte.ts';
  // owner: the team that owns what the action changes; what: the action, for the accessible name ('restart payments')
  let { owner, what = '' }: { owner: string; what?: string } = $props();
  const a = $derived(access(owner));
</script>

{#if a.may !== 'change'}<span class="more who-can" data-who-can={a.who} data-access={a.may}>{a.may === 'view' && a.why.startsWith('Pacto is still') ? a.why : `Who can do this: team ${a.who}.`} {#if !a.why.startsWith('Pacto is still')}<a href="#/teams/{encodeURIComponent(a.who)}" aria-label={what ? `Ask them, team ${a.who}, to ${what}` : `Ask them, team ${a.who}`}>Ask them</a>{/if}</span>{/if}
