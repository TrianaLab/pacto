<script lang="ts">
  // WhoCan (unified audit round 1, U02, RC02): what a person who may not take an action sees in its place. It names who
  // can and offers a working ask (round 3, W03): a named member of the owning team, by email with the action and the object
  // in the subject, and the team's page with its contact routes. The reason comes from the one permission check
  // (lib/session.svelte.ts access), so every page says it the same way.
  import { access } from '../../lib/session.svelte.ts';
  import { api } from '../../lib/api.ts';
  import { cached } from '../data/core.ts';
  // owner: the team that owns what the action changes; what: the action, for the accessible name ('restart payments')
  let { owner, what = '' }: { owner: string; what?: string } = $props();
  const a = $derived(access(owner));
  const reading = $derived(a.may === 'view' && a.why.startsWith('Pacto is still'));
  // the team's first member who has an email, read once per team (cached) only when the ask is drawn
  let ask = $state<{ name: string; email: string } | null>(null);
  $effect(() => {
    const team = a.who, on = a.may !== 'change' && !reading;
    ask = null;
    if (!on || !team) return;
    let live = true;
    // a host that cannot read teams (a test's api, a static export) keeps the team page alone
    void Promise.resolve().then(() => cached(`team:team:${team}`, () => api.fleetTeam(`team:${team}`))).then((t) => { const m = (t?.members ?? []).find((x) => x.email); if (live && m) ask = { name: m.identity, email: m.email! }; }, () => {});
    return () => { live = false; };
  });
  const mail = (m: { email: string }) => `mailto:${m.email}?subject=${encodeURIComponent(what ? `Please ${what}` : `A change to something team ${a.who} owns`)}`;
</script>

{#if a.may !== 'change'}<span class="more who-can" data-who-can={a.who} data-access={a.may}>{reading ? a.why : `Who can do this: team ${a.who}.`} {#if !reading}{#if ask}<a href={mail(ask)} data-who-can-ask={ask.email} aria-label={what ? `Ask ${ask.name} of team ${a.who} to ${what}` : `Ask ${ask.name} of team ${a.who}`}>Ask {ask.name}</a> or {/if}<a href="#/teams/{encodeURIComponent(a.who)}" aria-label={what ? `Ask them, team ${a.who}, to ${what}` : `Ask them, team ${a.who}`}>{ask ? 'open the team' : 'Ask them'}</a>{/if}</span>{/if}
