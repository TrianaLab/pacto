<script lang="ts">
  // Who can approve a request and an Ask them action (cold test 10 B5): the members of the teams it is asked of, but the
  // person asking, read through the one approval rule (data/approvalRule.ts). href: the decision to link in the message;
  // without one (before anything is asked) the list stands alone.
  import { approversOf, askHref, type Approver } from '../data/approvalRule.ts';
  let { teams, me = '', what = '', href = '' }: { teams: string[]; me?: string; what?: string; href?: string } = $props();
  let people = $state<Approver[] | null>(null);
  $effect(() => { const t = teams, m = me; people = null; let live = true; void approversOf(t, m).then((p) => { if (live) people = p; }); return () => { live = false; }; });
  const link = $derived(href ? new URL(href, location.href).href : '');
</script>

<p class="more" data-approvers={people?.length ?? ''}>{#if people === null}Reading who can approve…{:else if people.length}Who can approve: {people.map((p) => p.name).join(', ')}.{#if link}{' '}<a class="btn sm" data-ask-them href={askHref(people, what, link)}>Ask them</a>{/if}{:else}Pacto reads no one else{teams.length ? ` in team ${teams.join(' or ')}` : ''} who can approve it. Add a member to the team's owner policy.{/if}</p>
